package invoice

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/ianaindex"

	"github.com/ExtremTechniker/einvoice-validator/internal/report"
	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

// Expert is what the expert view shows next to the invoice: the source
// XML, where each field comes from and where each finding points to.
type Expert struct {
	XML      string    `json:"xml"`
	Origins  Origins   `json:"origins"`
	Findings []Finding `json:"findings"`
}

// Finding is an error or warning placed in the XML: its lines and the
// fields (Origins keys) it is about, if any.
type Finding struct {
	Level       string   `json:"level"`
	Code        string   `json:"code,omitempty"`
	Text        string   `json:"text"`
	Line        int      `json:"line,omitempty"`
	EndLine     int      `json:"end_line,omitempty"`
	Path        string   `json:"path,omitempty"`
	Fields      []string `json:"fields,omitempty"`
	Term        string   `json:"bt,omitempty"`
	InvoiceLine string   `json:"invoice_line,omitempty"`
}

// ReadExpert reads the invoice with origins and places the errors and
// warnings of a validation (messages with locations, as the full report
// has them) in the XML.
func ReadExpert(doc []byte, msgs []report.Message) (*Data, *Expert, error) {
	if xmltree.HasUTF16BOM(doc) {
		if utf8, err := xmltree.DecodeBOM(doc); err == nil {
			doc = utf8
		}
	}
	tree, err := xmltree.Parse(doc, "")
	if err != nil {
		return nil, nil, err
	}
	r := &reader{o: Origins{}}
	d, err := r.read(tree)
	if err != nil {
		return nil, nil, err
	}
	o := r.o
	idx := o.index()
	ex := &Expert{XML: displayXML(doc), Origins: o, Findings: []Finding{}}
	for _, m := range msgs {
		if m.Level != "error" && m.Level != "warning" {
			continue
		}
		f := Finding{Level: m.Level, Code: m.Code, Text: m.Text, InvoiceLine: m.InvoiceLine}
		if m.Field != nil {
			f.Term = m.Field.ID
		}
		if n := tree.Resolve(m.Location); n != nil {
			f.Line, f.EndLine, f.Path = n.Line, max(n.EndLine, n.Line), r.paths.path(n)
			f.Fields = idx.at(n)
			if len(f.Fields) == 0 || strings.HasPrefix(o[f.Fields[0]].Term, "BG-") {
				// The rule sits on a container (the whole invoice, the
				// totals, a VAT entry): its subject is the first business
				// term the message names there, and the finding points to
				// that field's element rather than to the container's tag.
				if named := idx.mentioned(n, m.Terms); len(named) > 0 {
					v := o[named[0]]
					f.Line, f.EndLine, f.Path = v.Line, v.EndLine, v.Path
					f.Fields = append(named, f.Fields...)
				}
			}
		} else if m.Line > 0 {
			f.Line, f.EndLine = m.Line, m.Line
			f.Fields = o.AtLine(m.Line)
		}
		ex.Findings = append(ex.Findings, f)
	}
	return d, ex, nil
}

// encodingRE finds the encoding in the XML declaration.
var encodingRE = regexp.MustCompile(`^\s*<\?xml[^>]*?encoding\s*=\s*["']([A-Za-z0-9._:-]+)["']`)

// displayXML is the document as UTF-8 text for the source view. The parser
// decodes the declared encoding (ISO-8859-1, windows-1252 …) itself; the
// view needs it decoded too, or JSON turns every umlaut into U+FFFD. Line
// breaks stay where they are, so the line numbers still match.
func displayXML(doc []byte) string {
	if utf8.Valid(doc) {
		return string(doc)
	}
	if m := encodingRE.FindSubmatch(doc); m != nil {
		if enc, err := ianaindex.IANA.Encoding(string(m[1])); err == nil && enc != nil {
			if out, err := enc.NewDecoder().Bytes(doc); err == nil {
				return string(out)
			}
		}
	}
	return strings.ToValidUTF8(string(doc), "\uFFFD")
}
