package invoice

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/ExtremTechniker/einvoice-validator/internal/testpdf"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("../../testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPrepareXML(t *testing.T) {
	xml := readFixture(t, "invoice-en16931.xml")
	doc, src, err := Prepare(context.Background(), xml)
	if err != nil {
		t.Fatal(err)
	}
	if string(doc) != string(xml) {
		t.Error("XML must be passed through unchanged")
	}
	want := Source{Type: "xml", Syntax: "CII", Guideline: "urn:cen.eu:en16931:2017", Profile: "EN 16931"}
	if src != want {
		t.Errorf("got %+v, want %+v", src, want)
	}
}

func TestPreparePDF(t *testing.T) {
	xml := readFixture(t, "invoice-en16931.xml")
	pdf := testpdf.WithAttachments(t, map[string][]byte{
		"notes.xml":    []byte("<notes/>"), // not an invoice, must be ignored
		"factur-x.xml": xml,
	})

	doc, src, err := Prepare(context.Background(), pdf)
	if err != nil {
		t.Fatal(err)
	}
	if string(doc) != string(xml) {
		t.Errorf("extracted XML differs:\n%s", doc)
	}
	if src.Type != "pdf" || src.Attachment != "factur-x.xml" || src.Profile != "EN 16931" {
		t.Errorf("unexpected source %+v", src)
	}
}

func TestPreparePDFUnknownAttachmentName(t *testing.T) {
	xml := readFixture(t, "invoice-en16931.xml")
	pdf := testpdf.WithAttachments(t, map[string][]byte{"invoice_4711.xml": xml})

	_, src, err := Prepare(context.Background(), pdf)
	if err != nil {
		t.Fatal(err)
	}
	if src.Attachment != "invoice_4711.xml" || src.Syntax != "CII" {
		t.Errorf("unexpected source %+v", src)
	}
}

func TestPreparePDFWithoutInvoice(t *testing.T) {
	if _, _, err := Prepare(context.Background(), testpdf.Blank()); !errors.Is(err, ErrNoXML) {
		t.Errorf("got %v, want ErrNoXML", err)
	}
	pdf := testpdf.WithAttachments(t, map[string][]byte{"other.xml": []byte("<x/>")})
	if _, _, err := Prepare(context.Background(), pdf); !errors.Is(err, ErrNoXML) {
		t.Errorf("got %v, want ErrNoXML", err)
	}
}

func TestPrepareRejectsGarbage(t *testing.T) {
	for name, in := range map[string]string{"empty": "", "blank": " \n", "text": "hello"} {
		if _, _, err := Prepare(context.Background(), []byte(in)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	if _, _, err := Prepare(context.Background(), []byte("%PDF-1.7\nbroken")); err == nil {
		t.Error("broken PDF: expected error")
	}
}

func TestProfileOf(t *testing.T) {
	cases := map[string]string{
		"urn:cen.eu:en16931:2017": "EN 16931",
		"urn:cen.eu:en16931:2017#conformant#urn:factur-x.eu:1p0:extended":       "EXTENDED",
		"urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic":           "BASIC",
		"urn:factur-x.eu:1p0:basicwl":                                           "BASIC WL",
		"urn:factur-x.eu:1p0:minimum":                                           "MINIMUM",
		"urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0": "XRECHNUNG",
		"urn:ferd:CrossIndustryDocument:invoice:1p0:comfort":                    "",
		"urn:cen.eu:en16931:2017#conformant#urn:zugferd.de:2p0:extended":        "EXTENDED",
	}
	for in, want := range cases {
		if got := profileOf(in); got != want {
			t.Errorf("profileOf(%q) = %q, want %q", in, got, want)
		}
	}
}
