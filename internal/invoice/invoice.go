// Package invoice turns an upload (ZUGFeRD/Factur-X PDF or plain XML) into the
// invoice XML that gets validated and tells which profile it claims.
package invoice

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func init() {
	// pdfcpu would otherwise create a config.yml in the user's config dir.
	model.ConfigPath = "disable"
}

var (
	ErrEmpty       = errors.New("empty document")
	ErrUnsupported = errors.New("document is neither a PDF nor XML")
	ErrNoXML       = errors.New("PDF does not contain an embedded invoice XML (factur-x.xml / zugferd-invoice.xml / xrechnung.xml)")
)

// Names the embedded XML has in the different specs, in order of preference.
var knownAttachmentNames = []string{
	"factur-x.xml",        // ZUGFeRD 2.1+ / Factur-X
	"zugferd-invoice.xml", // ZUGFeRD 2.0 and 1.0 (compared case-insensitively)
	"xrechnung.xml",       // XRechnung in a ZUGFeRD PDF
}

// Source describes where the XML came from.
type Source struct {
	Type       string `json:"type"`                 // "xml" or "pdf"
	Attachment string `json:"attachment,omitempty"` // file name inside the PDF
	Syntax     string `json:"syntax,omitempty"`     // CII, UBL-Invoice, UBL-CreditNote, ZUGFeRD-1
	Guideline  string `json:"guideline,omitempty"`  // BT-24 specification identifier
	Profile    string `json:"profile,omitempty"`    // MINIMUM, BASIC WL, BASIC, EN 16931, EXTENDED, XRECHNUNG
}

// Prepare returns the invoice XML contained in data.
func Prepare(ctx context.Context, data []byte) ([]byte, Source, error) {
	// UTF-16 XML (with byte order mark) is converted by the XML parser; only
	// the profile detection needs it as UTF-8 here.
	text := data
	if xmltree.HasUTF16BOM(data) {
		if utf8, err := xmltree.DecodeBOM(data); err == nil {
			text = utf8
		}
	}
	trimmed := bytes.TrimLeft(text, "\xef\xbb\xbf \t\r\n")
	if len(trimmed) == 0 {
		return nil, Source{}, ErrEmpty
	}

	// XML first: an XML document may mention "%PDF-" (a comment, a note),
	// a PDF never starts with '<'.
	if trimmed[0] == '<' {
		src := describe(trimmed)
		src.Type = "xml"
		return data, src, nil
	}

	// The PDF spec allows junk before the header within the first 1024 bytes.
	if bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")) {
		doc, name, err := extractFromPDF(ctx, data)
		if err != nil {
			return nil, Source{Type: "pdf"}, err
		}
		src := describe(doc)
		src.Type = "pdf"
		src.Attachment = name
		return doc, src, nil
	}
	return nil, Source{}, ErrUnsupported
}

func extractFromPDF(ctx context.Context, data []byte) ([]byte, string, error) {
	conf := model.NewStatelessConfiguration()
	conf.ValidationMode = model.ValidationRelaxed

	// Only the attachment is needed: do not validate the PDF against the PDF
	// spec (many real ZUGFeRD files violate details such as AFRelationship in
	// a PDF 1.3 header, which says nothing about the invoice).
	pdf, err := api.ReadContext(ctx, bytes.NewReader(data), conf)
	if err != nil {
		return nil, "", fmt.Errorf("read PDF: %w", err)
	}
	attachments, err := embeddedFiles(pdf.XRefTable)
	if err != nil {
		return nil, "", fmt.Errorf("read PDF attachments: %w", err)
	}

	// Rank by file name first and decode one attachment at a time, best
	// rank first: the first readable invoice is the answer, so at most one
	// decoded attachment is held, and an unreadable extra .xml file (a time
	// sheet, a broken stream) does not hide the invoice.
	type candidate struct {
		embedded
		rank int
	}
	var candidates []candidate
	for _, a := range attachments {
		base := strings.ToLower(path.Base(strings.ReplaceAll(a.name, `\`, "/")))
		if !strings.HasSuffix(base, ".xml") {
			continue
		}
		rank := slices.Index(knownAttachmentNames, base)
		if rank < 0 {
			rank = len(knownAttachmentNames)
		}
		candidates = append(candidates, candidate{embedded: a, rank: rank})
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int { return a.rank - b.rank })

	var firstErr error
	decoded := 0
	for i, c := range candidates {
		if i == maxCandidates || decoded > maxDecodedTotal {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		content, err := c.load()
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("attachment %q: %w", c.name, err)
			}
			continue
		}
		decoded += len(content)
		// Unknown file name: only take it if it really is an invoice.
		if c.rank == len(knownAttachmentNames) && describe(content).Syntax == "" {
			continue
		}
		return content, c.name, nil
	}
	if firstErr != nil {
		return nil, "", fmt.Errorf("%w (%v)", ErrNoXML, firstErr)
	}
	return nil, "", ErrNoXML
}

// describe reads just enough of the XML to identify syntax and profile.
// It never fails: unknown documents give an empty Source and are left to
// the validator to reject.
func describe(doc []byte) Source {
	var src Source
	dec := xml.NewDecoder(bytes.NewReader(doc))
	dec.Strict = false

	var stack []string
	for {
		tok, err := dec.Token()
		if err != nil {
			return src
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if len(stack) == 0 {
				switch {
				case t.Name.Local == "CrossIndustryInvoice" && t.Name.Space == "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100":
					src.Syntax = "CII"
				case t.Name.Local == "CrossIndustryDocument":
					src.Syntax = "ZUGFeRD-1"
				case t.Name.Local == "Invoice" && strings.HasPrefix(t.Name.Space, "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"):
					src.Syntax = "UBL-Invoice"
				case t.Name.Local == "CreditNote" && strings.HasPrefix(t.Name.Space, "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"):
					src.Syntax = "UBL-CreditNote"
				default:
					return src
				}
			}
			stack = append(stack, t.Name.Local)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			// The guideline comes first in every syntax; stop once past it.
			if len(stack) == 1 && src.Guideline != "" {
				return src
			}
		case xml.CharData:
			if src.Guideline != "" || len(stack) < 2 {
				continue
			}
			if isGuidelinePath(stack) {
				src.Guideline = strings.TrimSpace(string(t))
				src.Profile = profileOf(src.Guideline)
			}
		}
	}
}

func isGuidelinePath(stack []string) bool {
	switch {
	// CII: /rsm:CrossIndustryInvoice/rsm:ExchangedDocumentContext/ram:GuidelineSpecifiedDocumentContextParameter/ram:ID
	case len(stack) == 4 && stack[1] == "ExchangedDocumentContext" && stack[2] == "GuidelineSpecifiedDocumentContextParameter" && stack[3] == "ID":
		return true
	// ZUGFeRD 1: /rsm:CrossIndustryDocument/rsm:SpecifiedExchangedDocumentContext/ram:GuidelineSpecifiedDocumentContextParameter/ram:ID
	case len(stack) == 4 && stack[1] == "SpecifiedExchangedDocumentContext" && stack[2] == "GuidelineSpecifiedDocumentContextParameter" && stack[3] == "ID":
		return true
	// UBL: /Invoice/cbc:CustomizationID
	case len(stack) == 2 && stack[1] == "CustomizationID":
		return true
	}
	return false
}

func profileOf(guideline string) string {
	g := strings.ToLower(guideline)
	switch {
	case strings.Contains(g, "xrechnung"):
		return "XRECHNUNG"
	case strings.HasSuffix(g, ":extended") || strings.Contains(g, "zugferd.de:2p0:extended") || strings.Contains(g, ":extended#"):
		return "EXTENDED"
	case strings.HasSuffix(g, ":basicwl"):
		return "BASIC WL"
	case strings.HasSuffix(g, ":basic"):
		return "BASIC"
	case strings.HasSuffix(g, ":minimum"):
		return "MINIMUM"
	case g == "urn:cen.eu:en16931:2017" || strings.HasSuffix(g, ":en16931"):
		return "EN 16931"
	case strings.Contains(g, "zugferd.de:1p0:"):
		return "ZUGFeRD 1 " + strings.ToUpper(g[strings.LastIndex(g, ":")+1:])
	}
	return ""
}

// maxAttachment caps the decoded size of an embedded file (a variable for tests).
var maxAttachment int64 = 50 << 20

// maxCandidates and maxDecodedTotal bound the work one PDF can cause: at
// most this many .xml attachments are decoded, and none after this many
// decoded bytes in total.
const (
	maxCandidates   = 16
	maxDecodedTotal = 100 << 20
)

type embedded struct {
	name string
	load func() ([]byte, error)
}

// embeddedFiles lists the files of the EmbeddedFiles name tree and of the
// catalog's /AF array (PDF/A-3 associated files), without relying on pdfcpu's
// validation pass.
func embeddedFiles(xrt *model.XRefTable) ([]embedded, error) {
	cat, err := xrt.Catalog()
	if err != nil {
		return nil, err
	}
	var out []embedded
	seen := map[string]bool{}
	visited := map[types.Object]bool{}

	addSpec := func(keyName string, o types.Object) {
		spec, err := xrt.DereferenceDict(o)
		if err != nil || spec == nil {
			return
		}
		name := ""
		for _, k := range []string{"UF", "F"} {
			if v, ok := spec.Find(k); ok {
				if s, err := xrt.DereferenceText(v); err == nil && s != "" {
					name = s
					break
				}
			}
		}
		if name == "" {
			name = keyName
		}
		efObj, ok := spec.Find("EF")
		if !ok {
			return
		}
		ef, err := xrt.DereferenceDict(efObj)
		if err != nil || ef == nil {
			return
		}
		streamObj, ok := ef.Find("UF")
		if !ok {
			streamObj, ok = ef.Find("F")
		}
		if !ok || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, embedded{name: name, load: func() ([]byte, error) {
			sd, _, err := xrt.DereferenceStreamDict(streamObj)
			if err != nil {
				return nil, err
			}
			if sd == nil {
				return nil, errors.New("missing stream")
			}
			if err := sd.DecodeWithLimit(maxAttachment); err != nil {
				return nil, err
			}
			return sd.Content, nil
		}})
	}

	var walk func(o types.Object, depth int)
	walk = func(o types.Object, depth int) {
		if depth > 32 {
			return
		}
		if ref, ok := o.(types.IndirectRef); ok {
			if visited[ref] {
				return
			}
			visited[ref] = true
		}
		node, err := xrt.DereferenceDict(o)
		if err != nil || node == nil {
			return
		}
		if kids, ok := node.Find("Kids"); ok {
			if arr, err := xrt.DereferenceArray(kids); err == nil {
				for _, k := range arr {
					walk(k, depth+1)
				}
			}
		}
		if names, ok := node.Find("Names"); ok {
			if arr, err := xrt.DereferenceArray(names); err == nil {
				for i := 0; i+1 < len(arr); i += 2 {
					key, _ := xrt.DereferenceText(arr[i])
					addSpec(key, arr[i+1])
				}
			}
		}
	}

	if namesObj, ok := cat.Find("Names"); ok {
		if names, err := xrt.DereferenceDict(namesObj); err == nil && names != nil {
			if ef, ok := names.Find("EmbeddedFiles"); ok {
				walk(ef, 0)
			}
		}
	}
	if af, ok := cat.Find("AF"); ok {
		if arr, err := xrt.DereferenceArray(af); err == nil {
			for _, spec := range arr {
				addSpec("", spec)
			}
		}
	}
	return out, nil
}
