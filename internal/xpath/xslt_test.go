package xpath

import (
	"testing"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

func TestXSLTSupport(t *testing.T) {
	doc, err := xmltree.Parse([]byte(testDoc), "test.xml")
	if err != nil {
		t.Fatal(err)
	}
	sc := &StaticContext{Namespaces: testNS.Namespaces, Functions: func(uri, local string, arity int) (Function, bool) {
		if uri == "urn:f" && local == "twice" && arity == 1 {
			return func(_ *Env, a []Sequence) (Sequence, error) {
				return Sequence{String(StringValue(a[0][0]) + StringValue(a[0][0]))}, nil
			}, true
		}
		return nil, false
	}}
	sc.Namespaces["f"] = "urn:f"
	for src, want := range map[string]string{
		"f:twice('ab')": "abab",
		"(/) instance of document-node(element())": "true",
		"ram:Line instance of element()+":          "true",
		"ram:Line instance of element()":           "false",
		"'x' instance of xs:string":                "true",
		"() instance of xs:string?":                "true",
		"1 instance of xs:decimal":                 "true",
		"format-dateTime('2026-12-04T09:48:05.315+01:00', '[D].[M].[Y] [H]:[m]:[s]')": "4.12.2026 9:48:05",
		"format-dateTime('2026-01-02T03:04:05Z', '[D01].[M01].[Y0001] [[x]]')":        "02.01.2026 [x]",
	} {
		e, err := Compile(src, sc)
		if err != nil {
			t.Errorf("%s: %v", src, err)
			continue
		}
		got, err := e.EvaluateString(doc.Element(), nil)
		if err != nil || got != want {
			t.Errorf("%s = %q (%v), want %q", src, got, err, want)
		}
	}
}

func TestPatterns(t *testing.T) {
	doc, err := xmltree.Parse([]byte(testDoc), "test.xml")
	if err != nil {
		t.Fatal(err)
	}
	root := doc.Element()
	line2 := root.ChildElements()[1]
	amount2 := line2.ChildElements()[0]
	total := root.ChildElements()[3]
	cur := total.Attrs[0]
	cases := []struct {
		pat  string
		node *xmltree.Node
		want bool
		prio float64
	}{
		{"ram:Line", line2, true, 0},
		{"ram:Line[2]", line2, true, 0.5},
		{"ram:Line[1]", line2, false, 0.5},
		{"ram:Line[ram:Code = 'Z']/ram:Amount", amount2, true, 0.5},
		{"rsm:Invoice//ram:Amount", amount2, true, 0.5},
		{"/rsm:Invoice/ram:Line", line2, true, 0.5},
		{"/ram:Line", line2, false, 0.5},
		{"//ram:Amount", amount2, true, 0.5},
		{"ram:*", line2, true, -0.25},
		{"*", line2, true, -0.5},
		{"node()", line2, true, -0.5},
		{"@currencyID", cur, true, 0},
		{"ram:Total/@*", cur, true, 0.5},
		{"@*", line2, false, -0.5},
		{"element(*, xs:base64Binary)", line2, false, 0},
		{"/", doc.Root, true, -0.5},
	}
	for _, c := range cases {
		p, err := CompilePattern(c.pat, testNS)
		if err != nil {
			t.Errorf("%s: %v", c.pat, err)
			continue
		}
		ok, err := p.Matches(c.node, nil)
		if err != nil || ok != c.want {
			t.Errorf("%s on <%s>: %v %v, want %v", c.pat, c.node.Name(), ok, err, c.want)
		}
		if pr := p.DefaultPriority(); pr != c.prio {
			t.Errorf("%s: priority %v, want %v", c.pat, pr, c.prio)
		}
	}
	p, err := CompilePattern("ram:Line | @*", testNS)
	if err != nil || len(p.Alternatives()) != 2 {
		t.Fatalf("union: %v", err)
	}
	if _, err := CompilePattern("ancestor::x", testNS); err == nil {
		t.Error("ancestor axis accepted in pattern")
	}
}

func TestParenthesizedPatterns(t *testing.T) {
	doc, err := xmltree.Parse([]byte(testDoc), "test.xml")
	if err != nil {
		t.Fatal(err)
	}
	amount2 := doc.Element().ChildElements()[1].ChildElements()[0]
	for pat, want := range map[string]bool{
		"(/rsm:Invoice | /rsm:Other)[true()]/ram:Line/ram:Amount":         true,
		"(/rsm:Invoice | /rsm:Other)[false()]/ram:Line/ram:Amount":        false,
		"(/rsm:Invoice/ram:Line[ram:Code = 'Z'] | /rsm:Other)/ram:Amount": true,
		"(/rsm:Invoice/ram:Line[ram:Code = 'X'] | /rsm:Other)/ram:Amount": false,
		"(ram:Amount | ram:Code)[. = '10.005']":                           true,
		"root()":                                                          false,
	} {
		p, err := CompilePattern(pat, testNS)
		if err != nil {
			t.Errorf("%s: %v", pat, err)
			continue
		}
		if ok, err := p.Matches(amount2, nil); ok != want || err != nil {
			t.Errorf("%s: %v %v, want %v", pat, ok, err, want)
		}
	}
	p, _ := CompilePattern("root()", testNS)
	if ok, _ := p.Matches(doc.Root, nil); !ok {
		t.Error("root() does not match the document node")
	}
}
