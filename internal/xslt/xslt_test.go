package xslt

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
	"github.com/ExtremTechniker/einvoice-validator/internal/xpath"
)

func parseFile(t *testing.T, file string) *xmltree.Document {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	d, err := xmltree.Parse(data, file)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestKoSITReports runs the KoSIT report stylesheets on report inputs that
// the KoSIT validator 1.6.3 serialized (--serialize-report-input) and
// requires the same report KoSIT (Saxon) produced from them.
func TestKoSITReports(t *testing.T) {
	rules := os.DirFS("../../rules/zugferd-2.5.2")
	for _, c := range []struct{ name, xsl string }{
		{"broken", "kosit/xrechnung-report.xsl"}, // Schematron errors
		{"xsdbad", "kosit/xrechnung-report.xsl"}, // schema error, no Schematron
		{"noscen", "kosit/default-report.xsl"},   // no scenario
	} {
		t.Run(c.name, func(t *testing.T) {
			s, err := Load(rules, c.xsl)
			if err != nil {
				t.Fatal(err)
			}
			in := parseFile(t, "../../testdata/kosit/"+c.name+"-reportInput.xml")
			doc := parseFile(t, "../../testdata/kosit/"+c.name+".xml")
			got, err := s.Transform(in, map[string]xpath.Sequence{"input-document": {doc.Root}})
			if err != nil {
				t.Fatal(err)
			}
			// round trip through the serializer, as the engine will use it
			out := Serialize(got.Root, s.Indent(), true)
			gotDoc, err := xmltree.Parse(out, "out.xml")
			if err != nil {
				t.Fatalf("serialized output does not parse: %v\n%s", err, out)
			}
			want := parseFile(t, "../../testdata/kosit/"+c.name+"-report.xml")
			if d := diff(want.Element(), gotDoc.Element(), "/"); d != "" {
				t.Errorf("report differs from KoSIT: %s", d)
				os.WriteFile(os.TempDir()+"/xslt-"+c.name+".xml", out, 0o644)
			}
		})
	}
}

// diff compares two trees: names, attributes and text; whitespace-only text
// (indentation) is ignored.
func diff(a, b *xmltree.Node, path string) string {
	if a.Space != b.Space || a.Local != b.Local {
		return fmt.Sprintf("%s: element {%s}%s vs {%s}%s", path, a.Space, a.Local, b.Space, b.Local)
	}
	path += a.Local
	attrs := func(n *xmltree.Node) []string {
		var out []string
		for _, at := range n.Attrs {
			out = append(out, "{"+at.Space+"}"+at.Local+"="+at.Value)
		}
		slices.Sort(out)
		return out
	}
	if x, y := attrs(a), attrs(b); !slices.Equal(x, y) {
		return fmt.Sprintf("%s: attributes\n  want %v\n  got  %v", path, x, y)
	}
	kids := func(n *xmltree.Node) []*xmltree.Node {
		var out []*xmltree.Node
		for _, c := range n.Children {
			if c.Kind == xmltree.TextNode && strings.TrimSpace(c.Value) == "" || c.Kind == xmltree.CommentNode {
				continue
			}
			out = append(out, c)
		}
		return out
	}
	ka, kb := kids(a), kids(b)
	for i := 0; i < len(ka) || i < len(kb); i++ {
		if i >= len(ka) || i >= len(kb) {
			return fmt.Sprintf("%s: %d vs %d children", path, len(ka), len(kb))
		}
		x, y := ka[i], kb[i]
		if x.Kind != y.Kind {
			return fmt.Sprintf("%s child %d: kind %v vs %v (%q / %q)", path, i, x.Kind, y.Kind, x.StringValue(), y.StringValue())
		}
		if x.Kind == xmltree.TextNode {
			if x.Value != y.Value {
				return fmt.Sprintf("%s text %d:\n  want %q\n  got  %q", path, i, x.Value, y.Value)
			}
			continue
		}
		if d := diff(x, y, path+"/"); d != "" {
			return d
		}
	}
	return ""
}
