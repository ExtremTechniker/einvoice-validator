package invoice

import (
	"os"
	"reflect"
	"testing"
)

func readFile(t *testing.T, file string) *Data {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	d, err := Read(b)
	if err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return d
}

// The same invoice in UBL and CII reads the same.
func TestReadUBLAndCIIAgree(t *testing.T) {
	ubl := readFile(t, "../../testdata/xrechnung/01.01a-INVOICE_ubl.xml")
	cii := readFile(t, "../../testdata/xrechnung/01.01a-INVOICE_uncefact.xml")
	if ubl.Syntax != "UBL" || cii.Syntax != "CII" {
		t.Fatalf("syntax %q / %q", ubl.Syntax, cii.Syntax)
	}
	ubl.Syntax, cii.Syntax = "", ""
	if !reflect.DeepEqual(ubl, cii) {
		t.Errorf("UBL and CII differ:\nUBL %+v\nCII %+v", ubl, cii)
	}
	d := cii
	for _, c := range []struct{ name, got, want string }{
		{"number", d.Number, "123456XX"},
		{"issue date", d.IssueDate, "2016-04-04"},
		{"Leitweg-ID", d.BuyerReference, "04011000-12345-03"},
		{"seller", d.Seller.Name, "[Seller name]"},
		{"seller VAT ID", d.Seller.VATID, "DE 123456789"},
		{"IBAN", d.Payment.IBAN, "DE79000000001234567890"},
		{"line period", d.Lines[0].PeriodStart, "2016-01-01"},
		{"note", d.Notes[0], "Es gelten unsere Allgem. Geschäftsbedingungen, die Sie unter […] finden."},
	} {
		if c.got != c.want {
			t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
		}
	}
	if len(d.Lines) == 0 || len(d.VAT) == 0 || d.Totals.Due == "" {
		t.Errorf("lines %d, VAT %d, due %q", len(d.Lines), len(d.VAT), d.Totals.Due)
	}
}

func TestReadOtherXML(t *testing.T) {
	if _, err := Read([]byte(`<a/>`)); err != ErrNotInvoice {
		t.Errorf("err = %v, want ErrNotInvoice", err)
	}
	if _, err := Read([]byte(`<a>`)); err == nil {
		t.Error("broken XML: no error")
	}
}

func TestReadCIIDetails(t *testing.T) {
	d := readFile(t, "../../testdata/valid-en16931.xml")
	if d.Number == "" || d.Seller.Name == "" || d.Buyer.Name == "" || len(d.Lines) == 0 || d.Totals.Due == "" {
		t.Errorf("incomplete: %+v", d)
	}
}
