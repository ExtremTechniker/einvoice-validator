package fields

import (
	"os"
	"testing"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

func load(t *testing.T) *Table {
	t.Helper()
	tab, err := Load(os.DirFS("../../rules/zugferd-2.5.2"), "fields.tsv")
	if err != nil {
		t.Fatal(err)
	}
	return tab
}

func TestLoadAll(t *testing.T) {
	tab := load(t)
	if len(tab.byID) < 1000 {
		t.Errorf("only %d terms", len(tab.byID))
	}
	if got := tab.Name("BT-27"); got != "Seller name" {
		t.Errorf("BT-27 = %q", got)
	}
}

func TestLocate(t *testing.T) {
	tab := load(t)
	data, err := os.ReadFile("../../testdata/valid-en16931.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := xmltree.Parse(data, "")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct{ loc, id, line string }{
		{"/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction[1]/ram:ApplicableHeaderTradeAgreement[1]/ram:SellerTradeParty[1]/ram:Name[1]", "BT-27", ""},
		// no BT of its own: nearest ancestor that is one
		{"/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction[1]/ram:ApplicableHeaderTradeSettlement[1]/ram:ApplicableTradeTax[1]", "BG-23", ""},
		{"/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction[1]/ram:IncludedSupplyChainTradeLineItem[1]/ram:SpecifiedLineTradeSettlement[1]/ram:SpecifiedTradeSettlementLineMonetarySummation[1]/ram:LineTotalAmount[1]", "BT-131", "1"},
	}
	for _, c := range cases {
		term, line := tab.Locate(doc, c.loc)
		if term == nil || term.ID != c.id || line != c.line {
			t.Errorf("%s: got %+v line %q, want %s line %q", c.loc, term, line, c.id, c.line)
		}
	}
	if m := tab.Mentioned("[BR-CO-15]-Invoice total amount with VAT (BT-112) = (BT-109) + (BT-110), BT-112"); len(m) != 3 || m[0].ID != "BT-112" || m[0].Name == "" {
		t.Errorf("mentioned %+v", m)
	}
}

func TestLocateEQName(t *testing.T) {
	tab := load(t)
	data, err := os.ReadFile("../../testdata/valid-en16931.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := xmltree.Parse(data, "")
	if err != nil {
		t.Fatal(err)
	}
	// SchXslt writes locations with EQNames
	loc := "/Q{urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100}CrossIndustryInvoice[1]/Q{urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100}SupplyChainTradeTransaction[1]/Q{urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100}ApplicableHeaderTradeAgreement[1]/Q{urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100}SellerTradeParty[1]/Q{urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100}Name[1]"
	if term, _ := tab.Locate(doc, loc); term == nil || term.ID != "BT-27" {
		t.Errorf("EQName location: %+v", term)
	}
	if term, _ := tab.Locate(doc, "/Q{urn:unknown}X[1]"); term != nil {
		t.Errorf("unknown namespace located: %+v", term)
	}
}

func TestInvoiceLineUBL(t *testing.T) {
	tab := load(t)
	data, err := os.ReadFile("../../testdata/xrechnung/01.01a-INVOICE_ubl.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := xmltree.Parse(data, "")
	if err != nil {
		t.Fatal(err)
	}
	loc := "/Q{urn:oasis:names:specification:ubl:schema:xsd:Invoice-2}Invoice[1]/Q{urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2}InvoiceLine[1]/Q{urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2}LineExtensionAmount[1]"
	if _, line := tab.Locate(doc, loc); line == "" {
		t.Error("no invoice line ID for UBL location")
	}
}
