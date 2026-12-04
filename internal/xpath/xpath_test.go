package xpath

import (
	"strings"
	"testing"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

const testDoc = `<?xml version="1.0"?>
<rsm:Invoice xmlns:rsm="urn:rsm" xmlns:ram="urn:ram">
  <ram:Line><ram:Amount>4.19</ram:Amount><ram:Code>S</ram:Code></ram:Line>
  <ram:Line><ram:Amount>10.005</ram:Amount><ram:Code>Z</ram:Code></ram:Line>
  <ram:Line><ram:Amount> 1 </ram:Amount><ram:Code>S</ram:Code></ram:Line>
  <ram:Total currencyID="EUR">15.195</ram:Total>
  <ram:Flag>true</ram:Flag>
  <ram:Empty/>
  <ram:Text>a  b
  c</ram:Text>
</rsm:Invoice>`

var testNS = &StaticContext{Namespaces: map[string]string{
	"rsm": "urn:rsm", "ram": "urn:ram", "xs": "http://www.w3.org/2001/XMLSchema",
}}

func evalString(t *testing.T, doc *xmltree.Document, src string) (string, error) {
	t.Helper()
	e, err := Compile(src, testNS)
	if err != nil {
		t.Fatalf("compile %q: %v", src, err)
	}
	s, err := e.Evaluate(doc.Element(), &Env{})
	if err != nil {
		return "", err
	}
	parts := make([]string, len(s))
	for i, it := range s {
		if n, ok := it.(*xmltree.Node); ok {
			parts[i] = "<" + n.Name() + ">"
		} else {
			parts[i] = it.(Atomic).String()
		}
	}
	return strings.Join(parts, ","), nil
}

func TestEvaluate(t *testing.T) {
	doc, err := xmltree.Parse([]byte(testDoc), "test.xml")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ expr, want string }{
		// arithmetic and typing
		{"1 + 2", "3"},
		{"1 div 4", "0.25"},
		{"10 div 3", "3.333333333333333333"},
		{"2 div 3", "0.666666666666666667"},
		{"-2 div 3", "-0.666666666666666667"},
		{"xs:decimal('4.19') * 100", "419"},
		{"round(2.5)", "3"},
		{"round(-2.5)", "-2"},
		{"round(xs:decimal('-0.5'))", "0"},
		{"round(1.005 * 100) div 100", "1.01"},
		{"0.1 + 0.2", "0.3"},
		{"xs:double('0.1') + xs:double('0.2')", "0.30000000000000004"},
		{"1e7", "1.0E7"},
		{"xs:double(100)", "100"},
		{"5 idiv 2", "2"},
		{"-5 mod 2", "-1"},
		{"ram:Line[1]/ram:Amount - 1", "3.1900000000000004"}, // untyped -> double
		{"xs:decimal(ram:Line[1]/ram:Amount) - 1", "3.19"},
		{"sum(ram:Line/ram:Amount)", "15.195"},
		{"sum(ram:Line/xs:decimal(ram:Amount))", "15.195"},
		{"sum(())", "0"},
		{"sum(ram:Line/ram:Nope)", "0"},
		{"abs(-3)", "3"},
		{"number('x')", "NaN"},
		{"number(ram:Total)", "15.195"},
		{"count(//ram:Line)", "3"},

		// comparisons
		{"ram:Line/ram:Code = 'Z'", "true"},
		{"ram:Line/ram:Code != 'S'", "true"},
		{"ram:Total = 15.195", "true"},
		{"ram:Flag = true()", "true"},
		{"ram:Line/ram:Amount = 1", "true"}, // " 1 " cast to double
		{"'abc' < 'abd'", "true"},
		{"1 eq 1.0", "true"},
		{"ram:Total/@currencyID eq 'EUR'", "true"},
		{"() = 1", "false"},
		{"ram:Nope != ''", "false"},

		// paths, predicates, axes
		{"ram:Line[ram:Code='S']/ram:Amount/string()", "4.19, 1 "},
		{"ram:Line[last()]/ram:Code/string()", "S"},
		{"(ram:Line/ram:Code)[2]/string()", "Z"},
		{"//ram:Amount[1]/string()", "4.19,10.005, 1 "},
		{"(//ram:Amount)[1]/string()", "4.19"},
		{"ram:Line[2]/preceding-sibling::*[1]/ram:Code/string()", "S"},
		{"count(ram:Line[2]/preceding-sibling::ram:Line)", "1"},
		{"name(ram:Total/..)", "rsm:Invoice"},
		{"local-name(ram:Total/@currencyID)", "currencyID"},
		{"ram:Line/xs:decimal(ram:Amount)", "4.19,10.005,1"},
		{"count(//*[not(*) and not(normalize-space())])", "1"},
		{"count(ram:Line | ram:Total | ram:Line)", "4"},
		{"count(ram:Line except ram:Line[1])", "2"},
		{"ram:Line[1] is ram:Line[1]", "true"},
		{"count(ancestor-or-self::*)", "1"},
		{"count(/rsm:Invoice/*:Line)", "3"},
		{"count(ram:*)", "7"},

		// strings
		{"normalize-space(ram:Text)", "a b c"},
		{"string-length('äöü')", "3"},
		{"upper-case('vat')", "VAT"},
		{"substring-after('10.005', '.')", "005"},
		{"substring('12345', 2, 3)", "234"},
		{"concat('a', 1, 'b')", "a1b"},
		{"string-join(('a','b'), '-')", "a-b"},
		{"matches('20261203', '^\\s*(\\d{4})(1[0-2]|0[1-9])(3[01]|[12][0-9]|0[1-9])\\s*$')", "true"},
		{"tokenize('30 58', '\\s')", "30,58"},
		{"translate('a:b', ':', '.')", "a.b"},
		{"contains(' DE FR ', ' DE ')", "true"},

		// FLWOR-ish
		{"for $a in (1,2,3) return $a * 2", "2,4,6"},
		{"for $a in (1,2), $b in (10,20) return $a + $b", "11,21,12,22"},
		{"some $c in ram:Line/ram:Code satisfies $c = 'Z'", "true"},
		{"every $c in ram:Line/ram:Code satisfies $c = 'S'", "false"},
		{"every $c in () satisfies false()", "true"},
		{"if (ram:Flag = 'true') then 'y' else 'n'", "y"},
		{"ram:Flag cast as xs:boolean", "true"},
		{"'x' castable as xs:decimal", "false"},
		{"1 to 3", "1,2,3"},
		{"exists(ram:Empty)", "true"},
		{"false", ""}, // a child element named "false"
	}
	for _, c := range cases {
		got, err := evalString(t, doc, c.expr)
		if err != nil {
			t.Errorf("%s: %v", c.expr, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s = %q, want %q", c.expr, got, c.want)
		}
	}
}

func TestDynamicErrors(t *testing.T) {
	doc, _ := xmltree.Parse([]byte(testDoc), "test.xml")
	cases := map[string]string{
		"xs:decimal('')":                          "FORG0001",
		"xs:decimal(ram:Empty)":                   "FORG0001",
		"xs:decimal(ram:Line/ram:Amount)":         "XPTY0004",
		"normalize-space(ram:Line)":               "XPTY0004",
		"ram:Empty - 1":                           "FORG0001",
		"'1' = 1":                                 "XPTY0004",
		"ram:Code cast as xs:boolean":             "XPTY0004",
		"ram:Line[1]/ram:Code cast as xs:boolean": "FORG0001",

		"1 div 0":           "FOAR0001",
		"$undefined":        "XPST0008",
		"(1, 2) and true()": "FORG0006",
	}
	for src, code := range cases {
		_, err := evalString(t, doc, src)
		xe, ok := err.(*Error)
		if !ok || xe.Code != code {
			t.Errorf("%s: got %v, want %s", src, err, code)
		}
	}
}

func TestCompileErrors(t *testing.T) {
	for _, src := range []string{"foo:bar", "unknown-fn()", "1 +", "a[", "x treat as xs:string", "x instance of foo()"} {
		if _, err := Compile(src, testNS); err == nil {
			t.Errorf("%q: expected compile error", src)
		}
	}
}

func TestDecimal(t *testing.T) {
	for in, want := range map[string]string{
		"1.50": "1.5", "-0.0": "0", "007": "7", ".5": "0.5", "+3.": "3", "100": "100",
	} {
		d, ok := ParseDecimal(in)
		if !ok || d.String() != want {
			t.Errorf("ParseDecimal(%q) = %q, %v", in, d.String(), ok)
		}
	}
	for _, bad := range []string{"", "1e3", "abc", "1.2.3", "- 1"} {
		if _, ok := ParseDecimal(bad); ok {
			t.Errorf("ParseDecimal(%q) should fail", bad)
		}
	}
}
