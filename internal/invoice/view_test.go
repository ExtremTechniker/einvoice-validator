package invoice

import (
	"os"
	"reflect"
	"strings"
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

func TestReadCIIWrongNamespace(t *testing.T) {
	if _, err := Read([]byte(`<x:CrossIndustryInvoice xmlns:x="urn:example"/>`)); err != ErrNotInvoice {
		t.Errorf("err = %v, want ErrNotInvoice", err)
	}
}

const (
	ublCbc = `xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2"`
	ublCac = `xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"`
)

// The special paths of the UBL reader, one small document each.
func TestReadUBLDetails(t *testing.T) {
	for _, c := range []struct {
		name  string
		xml   string
		check func(d *Data) string
	}{
		{"credit note lines and due date", `<CreditNote xmlns="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2" ` + ublCbc + ` ` + ublCac + `>
			<cbc:CreditNoteTypeCode>381</cbc:CreditNoteTypeCode>
			<cac:PaymentMeans><cbc:PaymentMeansCode>58</cbc:PaymentMeansCode><cbc:PaymentDueDate>2025-02-01</cbc:PaymentDueDate></cac:PaymentMeans>
			<cac:CreditNoteLine><cbc:ID>1</cbc:ID><cbc:CreditedQuantity unitCode="C62">3</cbc:CreditedQuantity></cac:CreditNoteLine>
		</CreditNote>`, func(d *Data) string {
			if d.TypeCode != "381" || d.DueDate != "2025-02-01" || len(d.Lines) != 1 || d.Lines[0].Quantity != "3" || d.Lines[0].Unit != "C62" {
				return "type, due date or line quantity missing"
			}
			return ""
		}},
		{"note subject code dropped", `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" ` + ublCbc + `>
			<cbc:Note>#ADU#Bitte überweisen.</cbc:Note><cbc:Note>#Kein Code</cbc:Note>
		</Invoice>`, func(d *Data) string {
			if len(d.Notes) != 2 || d.Notes[0] != "Bitte überweisen." || d.Notes[1] != "#Kein Code" {
				return "notes " + strings.Join(d.Notes, "|")
			}
			return ""
		}},
		{"tax total in invoice currency", `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" ` + ublCbc + ` ` + ublCac + `>
			<cbc:DocumentCurrencyCode>USD</cbc:DocumentCurrencyCode>
			<cac:TaxTotal><cbc:TaxAmount currencyID="EUR">9.00</cbc:TaxAmount></cac:TaxTotal>
			<cac:TaxTotal><cbc:TaxAmount currencyID="USD">10.00</cbc:TaxAmount>
				<cac:TaxSubtotal><cbc:TaxAmount currencyID="USD">10.00</cbc:TaxAmount></cac:TaxSubtotal></cac:TaxTotal>
		</Invoice>`, func(d *Data) string {
			if d.Totals.VAT != "10.00" || len(d.VAT) != 1 {
				return "VAT " + d.Totals.VAT
			}
			return ""
		}},
		{"attachments without tender and object references", `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" ` + ublCbc + ` ` + ublCac + `>
			<cac:AdditionalDocumentReference><cbc:ID>T</cbc:ID><cbc:DocumentTypeCode>50</cbc:DocumentTypeCode></cac:AdditionalDocumentReference>
			<cac:AdditionalDocumentReference><cbc:ID>O</cbc:ID><cbc:DocumentTypeCode>130</cbc:DocumentTypeCode></cac:AdditionalDocumentReference>
			<cac:AdditionalDocumentReference><cbc:ID>A</cbc:ID><cac:Attachment>
				<cbc:EmbeddedDocumentBinaryObject mimeCode="application/pdf" filename="a.pdf">QU
				JD</cbc:EmbeddedDocumentBinaryObject></cac:Attachment></cac:AdditionalDocumentReference>
		</Invoice>`, func(d *Data) string {
			if len(d.Attachments) != 1 || d.Attachments[0].ID != "A" || d.Attachments[0].Data != "QUJD" || d.Attachments[0].Filename != "a.pdf" {
				return "attachments wrong"
			}
			return ""
		}},
		{"direct debit", `<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" ` + ublCbc + ` ` + ublCac + `>
			<cac:PaymentMeans><cbc:PaymentMeansCode>59</cbc:PaymentMeansCode>
				<cac:PaymentMandate><cbc:ID>M1</cbc:ID><cac:PayerFinancialAccount><cbc:ID>DE02120300000000202051</cbc:ID></cac:PayerFinancialAccount></cac:PaymentMandate>
			</cac:PaymentMeans>
		</Invoice>`, func(d *Data) string {
			if d.Payment.MandateID != "M1" || d.Payment.DebitedIBAN != "DE02120300000000202051" {
				return "mandate or debited IBAN missing"
			}
			return ""
		}},
	} {
		d, err := Read([]byte(c.xml))
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if msg := c.check(d); msg != "" {
			t.Errorf("%s: %s (%+v)", c.name, msg, d)
		}
	}
}

func TestReadCIIAttachmentTypes(t *testing.T) {
	d, err := Read([]byte(`<rsm:CrossIndustryInvoice xmlns:rsm="urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100" xmlns:ram="urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100">
		<rsm:SupplyChainTradeTransaction><ram:ApplicableHeaderTradeAgreement>
			<ram:AdditionalReferencedDocument><ram:IssuerAssignedID>A</ram:IssuerAssignedID><ram:TypeCode>916</ram:TypeCode></ram:AdditionalReferencedDocument>
			<ram:AdditionalReferencedDocument><ram:IssuerAssignedID>T</ram:IssuerAssignedID><ram:TypeCode>50</ram:TypeCode></ram:AdditionalReferencedDocument>
			<ram:AdditionalReferencedDocument><ram:IssuerAssignedID>O</ram:IssuerAssignedID><ram:TypeCode>130</ram:TypeCode></ram:AdditionalReferencedDocument>
		</ram:ApplicableHeaderTradeAgreement></rsm:SupplyChainTradeTransaction>
	</rsm:CrossIndustryInvoice>`))
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Attachments) != 1 || d.Attachments[0].ID != "A" {
		t.Errorf("attachments %+v, want only A (916)", d.Attachments)
	}
}
