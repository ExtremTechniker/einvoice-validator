package xsd

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

var profileSchemas = map[string]string{
	"MINIMUM":  "ferd/Schema/0_Factur-X_1.09.2_MINIMUM/Factur-X_1.09.2_MINIMUM.xsd",
	"BASICWL":  "ferd/Schema/1_Factur-X_1.09.2_BASICWL/Factur-X_1.09.2_BASICWL.xsd",
	"BASIC":    "ferd/Schema/2_Factur-X_1.09.2_BASIC/Factur-X_1.09.2_BASIC.xsd",
	"EN16931":  "ferd/Schema/3_Factur-X_1.09.2_EN16931/Factur-X_1.09.2_EN16931.xsd",
	"EXTENDED": "ferd/Schema/4_Factur-X_1.09.2_EXTENDED/Factur-X_1.09.2_EXTENDED.xsd",
}

func TestLoadShippedSchemas(t *testing.T) {
	fsys := os.DirFS("../../rules/zugferd-2.5.2")
	for p, f := range profileSchemas {
		s, err := Load(fsys, f)
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		if len(s.elements) != 1 {
			t.Errorf("%s: %d global elements", p, len(s.elements))
		}
	}
}

const testXSD = `<?xml version="1.0"?>
<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:t="urn:t" targetNamespace="urn:t" elementFormDefault="qualified">
  <xs:element name="Root" type="t:RootType"/>
  <xs:complexType name="RootType">
    <xs:sequence>
      <xs:element name="ID" type="t:IDType"/>
      <xs:element name="Note" type="xs:string" minOccurs="0" maxOccurs="2"/>
      <xs:choice>
        <xs:element name="A" type="xs:boolean"/>
        <xs:element name="B" type="t:CodeType"/>
      </xs:choice>
      <xs:element name="Amount" type="t:AmountType" minOccurs="0" maxOccurs="unbounded"/>
    </xs:sequence>
  </xs:complexType>
  <xs:complexType name="IDType">
    <xs:simpleContent>
      <xs:extension base="xs:token">
        <xs:attribute name="schemeID" type="xs:token" use="required"/>
      </xs:extension>
    </xs:simpleContent>
  </xs:complexType>
  <xs:complexType name="AmountType">
    <xs:simpleContent>
      <xs:extension base="xs:decimal">
        <xs:attribute name="currencyID" type="t:CodeType"/>
      </xs:extension>
    </xs:simpleContent>
  </xs:complexType>
  <xs:simpleType name="CodeType">
    <xs:restriction base="xs:token">
      <xs:enumeration value="EUR"/>
      <xs:enumeration value="USD"/>
    </xs:restriction>
  </xs:simpleType>
</xs:schema>`

func validate(t *testing.T, doc string) []Error {
	t.Helper()
	s, err := Load(fstest.MapFS{"t.xsd": {Data: []byte(testXSD)}}, "t.xsd")
	if err != nil {
		t.Fatal(err)
	}
	d, err := xmltree.Parse([]byte(doc), "doc.xml")
	if err != nil {
		t.Fatal(err)
	}
	return s.Validate(d)
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name, doc string
		codes     []string
		contains  string
	}{
		{"valid", `<Root xmlns="urn:t"><ID schemeID="x"> a </ID><Note/><Note/><B>EUR</B><Amount currencyID="USD">1.5</Amount><Amount>2</Amount></Root>`, nil, ""},
		{"unknown root", `<Other xmlns="urn:t"/>`, []string{"cvc-elt.1.a"}, "Other"},
		{"wrong order", `<Root xmlns="urn:t"><Note/><ID schemeID="x">a</ID><A>true</A></Root>`, []string{"cvc-complex-type.2.4.a"}, `starting with element '{"urn:t":Note}'. One of '{"urn:t":ID}' is expected`},
		{"too many", `<Root xmlns="urn:t"><ID schemeID="x">a</ID><Note/><Note/><Note/><A>1</A></Root>`, []string{"cvc-complex-type.2.4.a"}, `"urn:t":A, "urn:t":B`},
		{"incomplete", `<Root xmlns="urn:t"><ID schemeID="x">a</ID></Root>`, []string{"cvc-complex-type.2.4.b"}, `"urn:t":Note, "urn:t":A, "urn:t":B`},
		{"after end", `<Root xmlns="urn:t"><ID schemeID="x">a</ID><A>1</A><Amount>1</Amount><X/></Root>`, []string{"cvc-complex-type.2.4.a"}, `"urn:t":Amount`},
		{"missing attribute", `<Root xmlns="urn:t"><ID>a</ID><A>1</A></Root>`, []string{"cvc-complex-type.4"}, "schemeID"},
		{"foreign attribute", `<Root xmlns="urn:t"><ID schemeID="x" foo="1">a</ID><A>1</A></Root>`, []string{"cvc-complex-type.3.2.2"}, "foo"},
		{"bad boolean", `<Root xmlns="urn:t"><ID schemeID="x">a</ID><A>yes</A></Root>`, []string{"cvc-datatype-valid.1.2.1", "cvc-type.3.1.3"}, "'yes' is not a valid value for 'boolean'"},
		{"bad decimal", `<Root xmlns="urn:t"><ID schemeID="x">a</ID><A>1</A><Amount>1,5</Amount></Root>`, []string{"cvc-datatype-valid.1.2.1", "cvc-complex-type.2.2"}, "'1,5'"},
		{"bad enum", `<Root xmlns="urn:t"><ID schemeID="x">a</ID><B>GBP</B></Root>`, []string{"cvc-enumeration-valid", "cvc-type.3.1.3"}, "[EUR, USD]"},
		{"bad attr enum", `<Root xmlns="urn:t"><ID schemeID="x">a</ID><A>1</A><Amount currencyID="X">1</Amount></Root>`, []string{"cvc-enumeration-valid", "cvc-attribute.3"}, ""},
		{"text in element-only", `<Root xmlns="urn:t">oops<ID schemeID="x">a</ID><A>1</A></Root>`, []string{"cvc-complex-type.2.3"}, ""},
		{"child in simple content", `<Root xmlns="urn:t"><ID schemeID="x"><X/></ID><A>1</A></Root>`, []string{"cvc-complex-type.2.2"}, ""},
		{"xsi allowed", `<Root xmlns="urn:t" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance" xsi:schemaLocation="urn:t t.xsd"><ID schemeID="x">a</ID><A>1</A></Root>`, nil, ""},
	}
	for _, c := range cases {
		errs := validate(t, c.doc)
		var codes []string
		var msgs []string
		for _, e := range errs {
			codes = append(codes, e.Code)
			msgs = append(msgs, e.Msg)
		}
		if strings.Join(codes, " ") != strings.Join(c.codes, " ") {
			t.Errorf("%s: codes %v, want %v (%v)", c.name, codes, c.codes, msgs)
			continue
		}
		if c.contains != "" && !strings.Contains(strings.Join(msgs, "\n"), c.contains) {
			t.Errorf("%s: messages %q do not contain %q", c.name, msgs, c.contains)
		}
	}
}

func TestUnsupportedConstructsFailLoading(t *testing.T) {
	for name, body := range map[string]string{
		"substitution":   `<xs:element name="A" type="xs:string" substitutionGroup="B"/>`,
		"complexContent": `<xs:complexType name="X"><xs:complexContent><xs:extension base="xs:string"/></xs:complexContent></xs:complexType>`,
		"group":          `<xs:group name="G"><xs:sequence/></xs:group>`,
		"ref":            `<xs:complexType name="X"><xs:sequence><xs:element ref="Y"/></xs:sequence></xs:complexType>`,
		"unknown facet":  `<xs:simpleType name="S"><xs:restriction base="xs:string"><xs:assertion test="true()"/></xs:restriction></xs:simpleType>`,
	} {
		xsd := `<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema">` + body + `</xs:schema>`
		if _, err := Load(fstest.MapFS{"x.xsd": {Data: []byte(xsd)}}, "x.xsd"); err == nil {
			t.Errorf("%s: expected load error", name)
		}
	}
}
