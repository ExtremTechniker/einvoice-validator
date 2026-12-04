package invoice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf16"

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

func TestPrepareUTF16XML(t *testing.T) {
	xml := readFixture(t, "invoice-en16931.xml")
	text := strings.Replace(string(xml), `encoding="UTF-8"`, `encoding="UTF-16"`, 1)
	for _, bigEndian := range []bool{false, true} {
		u := utf16.Encode([]rune(text))
		data := []byte{0xFF, 0xFE}
		if bigEndian {
			data = []byte{0xFE, 0xFF}
		}
		for _, c := range u {
			if bigEndian {
				data = append(data, byte(c>>8), byte(c))
			} else {
				data = append(data, byte(c), byte(c>>8))
			}
		}
		doc, src, err := Prepare(context.Background(), data)
		if err != nil {
			t.Fatalf("big endian %v: %v", bigEndian, err)
		}
		if !bytes.Equal(doc, data) {
			t.Error("UTF-16 XML must be passed through unchanged (the parser converts it)")
		}
		if src.Type != "xml" || src.Syntax != "CII" || src.Profile != "EN 16931" {
			t.Errorf("big endian %v: unexpected source %+v", bigEndian, src)
		}
	}
}

func TestPrepareXMLMentioningPDF(t *testing.T) {
	xml := readFixture(t, "invoice-en16931.xml")
	data := []byte(strings.Replace(string(xml), "?>", "?><!-- converted from %PDF-1.7 original -->", 1))
	doc, src, err := Prepare(context.Background(), data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(doc, data) || src.Type != "xml" || src.Syntax != "CII" {
		t.Errorf("XML mentioning %%PDF- must be treated as XML, got %+v", src)
	}
}

func TestPreparePDFUnreadableAttachment(t *testing.T) {
	xml := readFixture(t, "invoice-en16931.xml")
	defer func(old int64) { maxAttachment = old }(maxAttachment)
	maxAttachment = int64(len(xml)) + 1024

	// factur-x.xml decodes beyond the limit (unreadable); the invoice under
	// the next known name must still be found.
	pdf := testpdf.WithAttachments(t, map[string][]byte{
		"factur-x.xml":        bytes.Repeat([]byte("<x/>"), len(xml)),
		"zugferd-invoice.xml": xml,
	})
	doc, src, err := Prepare(context.Background(), pdf)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(doc, xml) || src.Attachment != "zugferd-invoice.xml" {
		t.Errorf("got attachment %q", src.Attachment)
	}

	// only unreadable attachments: no invoice, and the reason is named
	pdf = testpdf.WithAttachments(t, map[string][]byte{"factur-x.xml": bytes.Repeat([]byte("<x/>"), len(xml))})
	_, _, err = Prepare(context.Background(), pdf)
	if !errors.Is(err, ErrNoXML) || !strings.Contains(err.Error(), "factur-x.xml") {
		t.Errorf("got %v, want ErrNoXML naming the attachment", err)
	}
}

func TestPreparePDFLimitsCandidates(t *testing.T) {
	xml := readFixture(t, "invoice-en16931.xml")
	files := map[string][]byte{}
	for i := range maxCandidates {
		files[fmt.Sprintf("extra-%02d.xml", i)] = []byte("<x/>")
	}
	files["zz-invoice.xml"] = xml // unknown name, after the limit
	pdf := testpdf.WithAttachments(t, files)
	if _, _, err := Prepare(context.Background(), pdf); !errors.Is(err, ErrNoXML) {
		t.Errorf("got %v, want ErrNoXML once %d attachments were examined", err, maxCandidates)
	}
	// a known name is ranked first, however many other attachments there are
	files["factur-x.xml"] = xml
	pdf = testpdf.WithAttachments(t, files)
	if _, src, err := Prepare(context.Background(), pdf); err != nil || src.Attachment != "factur-x.xml" {
		t.Errorf("got %+v, %v", src, err)
	}
}
