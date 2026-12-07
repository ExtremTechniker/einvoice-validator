package invoice

import (
	"slices"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/fields"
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

// mentioned returns the keys of the first of terms that has fields inside n.
func (o Origins) mentioned(n *xmltree.Node, terms []fields.Term) []string {
	for _, t := range terms {
		var keys []string
		for k, v := range o {
			if v.Term == t.ID && inside(v.node, n) {
				keys = append(keys, k)
			}
		}
		if len(keys) > 0 {
			slices.Sort(keys)
			return keys
		}
	}
	return nil
}

func inside(n, ancestor *xmltree.Node) bool {
	for ; n != nil; n = n.Parent {
		if n == ancestor {
			return true
		}
	}
	return false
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
	d, o, err := ReadDocument(tree, true)
	if err != nil {
		return nil, nil, err
	}
	ex := &Expert{XML: string(doc), Origins: o, Findings: []Finding{}}
	for _, m := range msgs {
		if m.Level != "error" && m.Level != "warning" {
			continue
		}
		f := Finding{Level: m.Level, Code: m.Code, Text: m.Text, InvoiceLine: m.InvoiceLine}
		if m.Field != nil {
			f.Term = m.Field.ID
		}
		if n := tree.Resolve(m.Location); n != nil {
			f.Line, f.EndLine, f.Path = n.Line, max(n.EndLine, n.Line), NodePath(n)
			f.Fields = o.At(n)
			if len(f.Fields) == 0 || strings.HasPrefix(o[f.Fields[0]].Term, "BG-") {
				// The rule sits on a container (the totals, a VAT entry): its
				// subject is the first business term the message names there.
				f.Fields = append(o.mentioned(n, m.Terms), f.Fields...)
			}
		} else if m.Line > 0 {
			f.Line, f.EndLine = m.Line, m.Line
			f.Fields = o.AtLine(m.Line)
		}
		ex.Findings = append(ex.Findings, f)
	}
	return d, ex, nil
}
