package schematron

import (
	"fmt"
	"io/fs"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
	"github.com/ExtremTechniker/einvoice-validator/internal/xslt"
)

// Rules runs a rule set against a document.
type Rules interface {
	Run(doc *xmltree.Document) ([]Finding, error)
}

// XSLT is a compiled Schematron stylesheet of any compiler (ISO skeleton,
// SchXslt, …), run by the XSLT processor; its SVRL output is the result.
// This is what the KoSIT validator does.
type XSLT struct {
	s    *xslt.Stylesheet
	file string
}

// LoadXSLT compiles the Schematron XSLT file (and what it imports) from fsys.
func LoadXSLT(fsys fs.FS, file string) (*XSLT, error) {
	s, err := xslt.Load(fsys, file)
	if err != nil {
		return nil, fmt.Errorf("schematron %s: %w", file, err)
	}
	return &XSLT{s: s, file: file}, nil
}

// Run transforms doc and reads failed asserts and successful reports from
// the SVRL in document order; Context is the context of the last fired rule.
func (x *XSLT) Run(doc *xmltree.Document) ([]Finding, error) {
	out, err := x.s.Transform(doc, nil)
	if err != nil {
		return nil, fmt.Errorf("schematron %s: %w", x.file, err)
	}
	root := out.Element()
	if root == nil || root.Space != nsSVRL || root.Local != "schematron-output" {
		return nil, fmt.Errorf("schematron %s: no svrl:schematron-output produced", x.file)
	}
	var findings []Finding
	context := ""
	for _, n := range root.ChildElements() {
		if n.Space != nsSVRL {
			continue
		}
		switch n.Local {
		case "fired-rule":
			context, _ = n.Attr("context")
		case "failed-assert", "successful-report":
			f := Finding{Report: n.Local == "successful-report", Context: context}
			f.ID, _ = n.Attr("id")
			f.Flag, _ = n.Attr("flag")
			f.Role, _ = n.Attr("role")
			f.Location, _ = n.Attr("location")
			f.Test, _ = n.Attr("test")
			for _, c := range n.ChildElements() {
				if c.Space == nsSVRL && c.Local == "text" {
					f.Text = c.StringValue()
					break
				}
			}
			findings = append(findings, f)
		}
	}
	return findings, nil
}
