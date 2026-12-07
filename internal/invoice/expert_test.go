package invoice

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/ExtremTechniker/einvoice-validator/internal/fields"
	"github.com/ExtremTechniker/einvoice-validator/internal/report"
	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

// A credit note with an allowance and a charge on document level.
const creditNote = `<?xml version="1.0" encoding="UTF-8"?>
<CreditNote xmlns="urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"
  xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
  xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">
  <cbc:ID>GS-1</cbc:ID>
  <cbc:IssueDate>2026-01-10</cbc:IssueDate>
  <cbc:CreditNoteTypeCode>381</cbc:CreditNoteTypeCode>
  <cbc:DocumentCurrencyCode>EUR</cbc:DocumentCurrencyCode>
  <cac:PaymentMeans>
    <cbc:PaymentMeansCode>58</cbc:PaymentMeansCode>
    <cbc:PaymentDueDate>2026-02-10</cbc:PaymentDueDate>
  </cac:PaymentMeans>
  <cac:AllowanceCharge>
    <cbc:ChargeIndicator>false</cbc:ChargeIndicator>
    <cbc:Amount currencyID="EUR">5.00</cbc:Amount>
  </cac:AllowanceCharge>
  <cac:AllowanceCharge>
    <cbc:ChargeIndicator>true</cbc:ChargeIndicator>
    <cbc:Amount currencyID="EUR">2.00</cbc:Amount>
  </cac:AllowanceCharge>
  <cac:LegalMonetaryTotal>
    <cbc:TaxInclusiveAmount currencyID="EUR">97.00</cbc:TaxInclusiveAmount>
    <cbc:PayableAmount currencyID="EUR">97.00</cbc:PayableAmount>
  </cac:LegalMonetaryTotal>
  <cac:CreditNoteLine>
    <cbc:ID>1</cbc:ID>
    <cbc:CreditedQuantity unitCode="H87">2</cbc:CreditedQuantity>
    <cbc:LineExtensionAmount currencyID="EUR">100.00</cbc:LineExtensionAmount>
    <cac:InvoicePeriod><cbc:EndDate>2026-01-31</cbc:EndDate></cac:InvoicePeriod>
  </cac:CreditNoteLine>
</CreditNote>`

func TestOriginsCreditNote(t *testing.T) {
	d, ex, err := ReadExpert([]byte(creditNote), nil)
	if err != nil {
		t.Fatal(err)
	}
	if d.DueDate != "2026-02-10" || len(d.Lines) != 1 || d.Lines[0].Quantity != "2" {
		t.Fatalf("data %+v", d)
	}
	lines := strings.Split(creditNote, "\n")
	for k, want := range map[string]string{
		"type_code":                   "BT-3",
		"due_date":                    "BT-9",
		"lines.0":                     "BG-25",
		"lines.0.quantity":            "BT-129",
		"lines.0.unit":                "BT-130",
		"lines.0.period_end":          "BT-135",
		"allowances_charges.0":        "BG-20",
		"allowances_charges.0.amount": "BT-92",
		"allowances_charges.1":        "BG-21",
		"allowances_charges.1.amount": "BT-99",
		"totals.gross":                "BT-112",
	} {
		o, ok := ex.Origins[k]
		if !ok {
			t.Errorf("no origin for %s", k)
			continue
		}
		if o.Term != want {
			t.Errorf("%s is %s, want %s", k, o.Term, want)
		}
		if o.Line < 1 || o.EndLine > len(lines) {
			t.Errorf("%s: lines %d–%d", k, o.Line, o.EndLine)
		}
	}
	if got := ex.Origins["due_date"].Path; got != "/CreditNote/cac:PaymentMeans/cbc:PaymentDueDate" {
		t.Errorf("due_date path %s", got)
	}
	if got := ex.Origins["allowances_charges.1.amount"].Path; got != "/CreditNote/cac:AllowanceCharge[2]/cbc:Amount" {
		t.Errorf("charge path %s", got)
	}
	if got := lines[ex.Origins["lines.0.quantity"].Line-1]; !strings.Contains(got, "CreditedQuantity") {
		t.Errorf("quantity line %q", got)
	}
}

// Rules on the whole invoice (BR-CO-15 in UBL, context /ubl:Invoice) point
// to the field the message names, not to the root tag.
func TestReadExpertRootContext(t *testing.T) {
	const loc = "/Q{urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2}CreditNote[1]"
	_, ex, err := ReadExpert([]byte(creditNote), []report.Message{
		{Level: "error", Code: "BR-CO-15", Text: "x", Location: loc, Terms: []fields.Term{{ID: "BT-112"}, {ID: "BT-109"}}},
		{Level: "error", Code: "BR-01", Text: "y", Location: loc},
	})
	if err != nil {
		t.Fatal(err)
	}
	f := ex.Findings[0]
	gross := ex.Origins["totals.gross"]
	if len(f.Fields) == 0 || f.Fields[0] != "totals.gross" || f.Line != gross.Line || f.Path != gross.Path {
		t.Errorf("BR-CO-15: %+v, gross %+v", f, gross)
	}
	// nothing named: stays on the root element
	if f := ex.Findings[1]; f.Line > 4 || len(f.Fields) != 0 || f.Path != "/CreditNote" {
		t.Errorf("BR-01: %+v", f)
	}
}

// CII: a finding on a line amount lands on the line's field and group.
func TestReadExpertCII(t *testing.T) {
	b, err := os.ReadFile("../../testdata/valid-en16931.xml")
	if err != nil {
		t.Fatal(err)
	}
	loc := "/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction[1]/ram:IncludedSupplyChainTradeLineItem[1]/ram:SpecifiedLineTradeSettlement[1]/ram:SpecifiedTradeSettlementLineMonetarySummation[1]/ram:LineTotalAmount[1]"
	_, ex, err := ReadExpert(b, []report.Message{{Level: "warning", Text: "z", Location: loc}})
	if err != nil {
		t.Fatal(err)
	}
	f := ex.Findings[0]
	if len(f.Fields) < 2 || f.Fields[0] != "lines.0.amount" || f.Fields[len(f.Fields)-1] != "lines.0" || f.Line != ex.Origins["lines.0.amount"].Line {
		t.Errorf("finding %+v", f)
	}
}

// The source view gets Latin-1 decoded; the line numbers stay.
func TestReadExpertLatin1(t *testing.T) {
	src := strings.Replace(creditNote, `encoding="UTF-8"`, `encoding="ISO-8859-1"`, 1)
	src = strings.Replace(src, "<cbc:ID>GS-1</cbc:ID>", "<cbc:ID>GS-1</cbc:ID>\n  <cbc:Note>M\xfcller</cbc:Note>", 1)
	d, ex, err := ReadExpert([]byte(src), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Notes) != 1 || d.Notes[0] != "Müller" {
		t.Errorf("notes %q", d.Notes)
	}
	if !strings.Contains(ex.XML, "<cbc:Note>Müller</cbc:Note>") || strings.Contains(ex.XML, "�") {
		t.Errorf("xml not decoded")
	}
	if got := strings.Split(ex.XML, "\n")[ex.Origins["notes.0"].Line-1]; !strings.Contains(got, "Müller") {
		t.Errorf("note line %q", got)
	}
}

// The cached paths are the same as NodePath for every element, and At by
// index gives the same order as a walk over all origins.
func TestPatherMatchesNodePath(t *testing.T) {
	for _, file := range []string{"../../testdata/xrechnung/01.01a-INVOICE_ubl.xml", "../../testdata/valid-en16931.xml"} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := xmltree.Parse(b, "")
		if err != nil {
			t.Fatal(err)
		}
		var p pather
		var walk func(n *xmltree.Node)
		walk = func(n *xmltree.Node) {
			for _, c := range n.Children {
				if c.Kind != xmltree.ElementNode {
					continue
				}
				if got, want := p.path(c), naivePath(c); got != want {
					t.Errorf("%s: %s, want %s", file, got, want)
				}
				walk(c)
			}
		}
		walk(doc.Root)
	}
}

func naivePath(n *xmltree.Node) string {
	var steps []string
	for e := n; e != nil && e.Kind == xmltree.ElementNode; e = e.Parent {
		s := e.Name()
		k, pos := 0, 0
		for _, c := range e.Parent.Children {
			if c.Kind == xmltree.ElementNode && c.Local == e.Local && c.Space == e.Space {
				k++
				if c == e {
					pos = k
				}
			}
		}
		if k > 1 {
			s += "[" + strconv.Itoa(pos) + "]"
		}
		steps = append([]string{s}, steps...)
	}
	return "/" + strings.Join(steps, "/")
}
