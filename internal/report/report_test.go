package report

import (
	"strings"
	"testing"

	"github.com/ExtremTechniker/einvoice-validator/internal/fields"
)

func sample() *Report {
	r := &Report{ScenarioMatched: true, Scenario: "EN16931", Document: DocumentData{ID: "R-1", IssueDate: "20261203", Seller: "ACME"}}
	r.AddStep(Step{ID: "val-sch.1", Messages: []Message{
		{Level: "error", Code: "BR-CO-10", Text: "[BR-CO-10]-Sum (BT-106) = Σ (BT-131).", Location: "/rsm:X[1]",
			Field: &fields.Term{ID: "BG-22", Name: "DOCUMENT TOTALS"}, Terms: []fields.Term{{ID: "BT-106", Name: "Sum"}, {ID: "BT-131", Name: "Line net"}}},
		{Level: "warning", Code: "W-1", Text: "careful", Location: "/rsm:Y[1]", Field: &fields.Term{ID: "BT-131", Name: "Line net"}, InvoiceLine: "2"},
		{Level: "information", Code: "I-1", Text: "fyi"},
	}})
	r.Finish()
	return r
}

func TestView(t *testing.T) {
	r := sample()
	v := r.View(Options{Variant: VariantShort})
	if len(v.Messages) != 1 || v.Messages[0].Location != "" || v.Omitted != 2 || v.Errors != 1 || v.Warnings != 1 {
		t.Errorf("short view: %+v", v)
	}
	if len(r.Messages) != 3 || r.Messages[0].Location == "" {
		t.Error("View modified the report")
	}
	v = r.View(Options{MinLevel: "warning", MaxMessages: 1})
	if len(v.Messages) != 1 || v.Omitted != 2 || len(v.Steps[0].Messages) != 1 {
		t.Errorf("filtered view: %+v", v)
	}
	if err := (Options{Variant: "x"}).Validate(); err == nil {
		t.Error("bad variant accepted")
	}
}

func TestClerk(t *testing.T) {
	v := sample().View(Options{Variant: VariantClerk})
	txt := v.Text()
	for _, want := range []string{"Prüfergebnis: ABGELEHNT", "R-1 vom 03.12.2026", "BG-22 DOCUMENT TOTALS", "Sum (BT-106) = Σ (BT-131). [BR-CO-10]",
		"Rechnungsposition 2 › BT-131 Line net", "Betrifft auch: BT-106 Sum; BT-131 Line net", "Hinweise (1)"} {
		if !strings.Contains(txt, want) {
			t.Errorf("clerk text lacks %q:\n%s", want, txt)
		}
	}
	if strings.Contains(txt, "/rsm:") {
		t.Error("clerk text shows XPath")
	}
	if h := string(v.HTML()); !strings.Contains(h, "Rechnungsposition 2 › BT-131 Line net") || !strings.Contains(h, `class="verdict bad"`) {
		t.Errorf("clerk html:\n%s", h)
	}
}

func TestJUnit(t *testing.T) {
	r := sample().View(Options{})
	out := string(JUnit([]Line{r.Line("a.xml", 0), {File: "b.pdf", Verdict: "ERROR", Error: "no XML"}}))
	for _, want := range []string{`tests="2" failures="1" errors="1"`, `<failure message="REJECTED: 1 error(s)"`, "BR-CO-10 (BG-22)", "<system-out>warning W-1 (BT-131) line 2"} {
		if !strings.Contains(out, want) {
			t.Errorf("junit lacks %q:\n%s", want, out)
		}
	}
}
