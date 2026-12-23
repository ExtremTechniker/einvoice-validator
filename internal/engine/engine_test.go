package engine_test

import (
	"context"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/ExtremTechniker/einvoice-validator/internal/engine"
	"github.com/ExtremTechniker/einvoice-validator/internal/report"
	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
	"github.com/ExtremTechniker/einvoice-validator/rules"
)

var (
	loadOnce sync.Once
	eng      *engine.Engine
	loadErr  error
)

func load(t *testing.T) *engine.Engine {
	t.Helper()
	loadOnce.Do(func() { eng, loadErr = engine.Load(rules.ZUGFeRD(), "scenarios.xml") })
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	return eng
}

func fixture(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/valid-en16931.xml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func validate(t *testing.T, doc string) *report.Report {
	t.Helper()
	r, err := load(t).Validate(context.Background(), []byte(doc), "test.xml")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func codes(r *report.Report) []string {
	var out []string
	for _, s := range r.Steps {
		for _, m := range s.Messages {
			out = append(out, m.Code)
		}
	}
	return out
}

func TestScenarios(t *testing.T) {
	if n := len(load(t).Scenarios()); n < 5 {
		t.Errorf("only %d scenarios", n)
	}
}

func TestAccepted(t *testing.T) {
	r := validate(t, fixture(t))
	if !r.Accepted || r.Verdict() != "ACCEPTED" || !strings.Contains(r.Scenario, "EN16931") {
		t.Fatalf("%s", r.Summary())
	}
	if r.Document.Seller != "Beispiel Lieferant GmbH" || r.Document.ID != "TEST-0002" {
		t.Errorf("document data %+v", r.Document)
	}
}

func TestSchematronError(t *testing.T) {
	// grand total no longer equals tax basis + VAT
	r := validate(t, strings.Replace(fixture(t), "<ram:GrandTotalAmount>238.00", "<ram:GrandTotalAmount>239.00", 1))
	if r.Accepted || r.Verdict() != "REJECTED" {
		t.Fatalf("%s", r.Summary())
	}
	var found bool
	for _, s := range r.Steps {
		for _, m := range s.Messages {
			if strings.HasPrefix(s.ID, "val-sch") && strings.Contains(m.Text, "BR-CO-15") && m.Level == "error" && m.Location != "" {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("BR-CO-15 missing:\n%s", r.Summary())
	}
}

func TestSchemaError(t *testing.T) {
	r := validate(t, strings.Replace(fixture(t), "<ram:LineID>1</ram:LineID>", "<ram:LineID>1</ram:LineID><ram:Bogus/>", 1))
	if r.Accepted || !slices.Contains(codes(r), "cvc-complex-type.2.4.a") {
		t.Fatalf("%s", r.Summary())
	}
	for _, s := range r.Steps {
		if strings.HasPrefix(s.ID, "val-sch") {
			t.Error("schematron must not run on a schema-invalid document")
		}
	}
}

func TestNotWellFormed(t *testing.T) {
	r := validate(t, "<a><b></a>")
	if r.Accepted || r.ScenarioMatched || !slices.Contains(codes(r), "generic-error") {
		t.Fatalf("%s", r.Summary())
	}
}

func TestNoScenario(t *testing.T) {
	r := validate(t, `<invoice xmlns="urn:example"/>`)
	if r.Accepted || r.ScenarioMatched || !slices.Contains(codes(r), "no-scenario") {
		t.Fatalf("%s", r.Summary())
	}
}

func TestDoctypeRefused(t *testing.T) {
	r := validate(t, `<?xml version="1.0"?><!DOCTYPE x [<!ENTITY e SYSTEM "file:///etc/passwd">]><x>&e;</x>`)
	if r.Accepted || !slices.Contains(codes(r), "generic-error") {
		t.Fatalf("%s", r.Summary())
	}
}

func TestReportRendering(t *testing.T) {
	r := validate(t, fixture(t))
	if x := string(r.XML()); !strings.Contains(x, "<rep:accept") {
		t.Errorf("xml report: %s", x)
	}
	if h := string(r.HTML()); !strings.Contains(h, "TEST-0002") {
		t.Error("html report lacks the invoice number")
	}
}

func TestConcurrent(t *testing.T) {
	doc := fixture(t)
	bad := strings.Replace(doc, "<ram:GrandTotalAmount>238.00", "<ram:GrandTotalAmount>239.00", 1)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			d, want := doc, true
			if i%2 == 1 {
				d, want = bad, false
			}
			r, err := load(t).Validate(context.Background(), []byte(d), "test.xml")
			if err != nil || r.Accepted != want {
				t.Errorf("run %d: err=%v accepted=%v", i, err, r != nil && r.Accepted)
			}
		})
	}
	wg.Wait()
}

// noID serves a configuration with the ids of all Schematron findings in one
// file removed (the FeRD rules up to 2.5.2 had findings without id).
type noID struct {
	fs.FS
	file string
}

func (f noID) Open(name string) (fs.File, error) {
	if path.Base(name) != f.file || strings.HasPrefix(name, "paths/") {
		return f.FS.Open(name)
	}
	b, err := fs.ReadFile(f.FS, name)
	if err != nil {
		return nil, err
	}
	b = regexp.MustCompile(`<xsl:attribute name="id">FX-SCH-R-[^<]*</xsl:attribute>`).ReplaceAll(b, nil)
	return fstest.MapFS{name: {Data: b}}.Open(name)
}

// A document reference of a type EN 16931 does not know.
func unknownReference(t *testing.T) string {
	return strings.Replace(fixture(t), "</ram:BuyerTradeParty>",
		"</ram:BuyerTradeParty><ram:AdditionalReferencedDocument><ram:IssuerAssignedID>X</ram:IssuerAssignedID><ram:TypeCode>999</ram:TypeCode></ram:AdditionalReferencedDocument>", 1)
}

// A Schematron finding without id makes KoSIT's report input invalid
// (svrl-kosit.xsd): processing error, verdict undefined, not accepted.
func TestFindingWithoutIDIsProcessingError(t *testing.T) {
	e, err := engine.Load(noID{rules.ZUGFeRD(), "FACTUR-X_EN16931.xslt"}, "scenarios.xml")
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Validate(context.Background(), []byte(unknownReference(t)), "test.xml")
	if err != nil {
		t.Fatal(err)
	}
	if r.Accepted || r.Verdict() != "ERROR" || !strings.Contains(r.ProcessingError, "Attribute 'id' must appear") {
		t.Fatalf("%s", r.Summary())
	}
}

// ZUGFeRD 2.6.0: findings have an id and a level, a mere warning is accepted.
func TestWarningIsAccepted(t *testing.T) {
	r := validate(t, unknownReference(t))
	if !r.Accepted || !slices.Contains(codes(r), "FX-SCH-R-001765") {
		t.Fatalf("%s", r.Summary())
	}
}

// ZUGFeRD 2.6.0, profile EXTENDED: old and new price next to the applicable
// one (BT-X-618), effective net price (BT-X-623). Two applicable prices are
// an error, and so is any of it in the profile EN 16931.
func TestPriceChangeExtended(t *testing.T) {
	price := func(amount, typ string) string {
		if typ != "" {
			typ = "<ram:TypeCode>" + typ + "</ram:TypeCode>"
		}
		return "<ram:NetPriceProductTradePrice>" + typ + "<ram:ChargeAmount>" + amount + "</ram:ChargeAmount></ram:NetPriceProductTradePrice>"
	}
	const effective = "<ram:EffectiveNetProductTradePrice><ram:ChargeAmount>100.00</ram:ChargeAmount></ram:EffectiveNetProductTradePrice>"
	doc := func(guideline, prices string) string {
		s := strings.Replace(fixture(t), "<ram:ID>urn:cen.eu:en16931:2017</ram:ID>", "<ram:ID>"+guideline+"</ram:ID>", 1)
		return regexp.MustCompile(`(?s)<ram:NetPriceProductTradePrice>.*?</ram:NetPriceProductTradePrice>`).ReplaceAllLiteralString(s, prices)
	}
	const extended = "urn:cen.eu:en16931:2017#conformant#urn:factur-x.eu:1p0:extended"
	good := price("100.00", "") + price("250.00", "AAL") + price("350.00", "AAK") + effective
	if r := validate(t, doc(extended, good)); !r.Accepted {
		t.Errorf("price change: %s", r.Summary())
	}
	if r := validate(t, doc(extended, price("100.00", "")+price("100.00", ""))); r.Accepted || !slices.Contains(codes(r), "BR-FXEXT-14") {
		t.Errorf("two applicable prices: %s", r.Summary())
	}
	if r := validate(t, doc("urn:cen.eu:en16931:2017", good)); r.Accepted {
		t.Errorf("EN 16931 accepts several prices: %s", r.Summary())
	}
}

// TestReportLikeKoSIT validates documents KoSIT 1.6.3 validated with the same
// configuration (testdata/kosit, reports produced by KoSIT with the FeRD rules
// 2.5.2, whose EN 16931 scenario is kept there for this test) and requires the
// same VARL report: this covers building the report input in Go (schema
// errors, Schematron output, no scenario) and running the report stylesheet.
func TestReportLikeKoSIT(t *testing.T) {
	e, err := engine.Load(os.DirFS("../../testdata/kosit/rules-2.5.2"), "scenarios.xml")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"broken", "xsdbad", "noscen"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("../../testdata/kosit/" + name + ".xml")
			if err != nil {
				t.Fatal(err)
			}
			r, err := e.Validate(context.Background(), data, "/kosit/"+name+".xml")
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile("../../testdata/kosit/" + name + "-report.xml")
			if err != nil {
				t.Fatal(err)
			}
			wantDoc, err := xmltree.Parse(want, "")
			if err != nil {
				t.Fatal(err)
			}
			if r.VARL == nil {
				t.Fatal("no VARL report")
			}
			if d := treeDiff(normalize(wantDoc.Element()), normalize(r.VARL.Element()), "/"); d != "" {
				t.Errorf("differs from KoSIT: %s", d)
			}
			if wantAccept := strings.Contains(string(want), "<rep:accept"); r.Accepted != wantAccept {
				t.Errorf("accepted %t, KoSIT %t", r.Accepted, wantAccept)
			}
			if h := r.KoSITHTML(); !strings.HasPrefix(string(h), "<!DOCTYPE html>\n<html") || !strings.Contains(string(h), "Prüfbericht") {
				t.Errorf("KoSIT HTML: %.200s", h)
			}
		})
	}
}

func loadBuiltin(t *testing.T) *engine.Engine {
	t.Helper()
	var src []engine.Source
	for _, c := range rules.Builtin() {
		src = append(src, engine.Source{FS: c.FS, Scenarios: c.Scenarios})
	}
	e, err := engine.LoadAll(src...)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// TestBuiltinConfigurations: ZUGFeRD and XRechnung together, with the
// ZUGFeRD configuration taking precedence for plain EN 16931 CII.
func TestBuiltinConfigurations(t *testing.T) {
	e := loadBuiltin(t)
	read := func(f string) []byte {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	ubl := read("../../testdata/xrechnung/01.01a-INVOICE_ubl.xml")
	cii := read("../../testdata/xrechnung/01.01a-INVOICE_uncefact.xml")
	cases := []struct {
		name, doc, scenario string
		accepted            bool
		codes               []string
	}{
		{"comfort", fixture(t), "ZUGFeRD 2.6.0/Factur-X 1.10.0 - Comfort (EN16931)", true, nil},
		{"xrechnung ubl", string(ubl), "EN16931 XRechnung (UBL Invoice)", true, nil},
		{"xrechnung cii", string(cii), "EN16931 XRechnung (CII)", true, nil},
		{"no buyer reference", regexpRemove(string(ubl), `<cbc:BuyerReference>[^<]*</cbc:BuyerReference>`), "EN16931 XRechnung (UBL Invoice)", false, []string{"BR-DE-15"}},
	}
	for _, c := range cases {
		r, err := e.Validate(context.Background(), []byte(c.doc), c.name)
		if err != nil {
			t.Fatal(err)
		}
		if r.Scenario != c.scenario || r.Accepted != c.accepted {
			t.Errorf("%s: scenario %q accepted %t\n%s", c.name, r.Scenario, r.Accepted, r.Summary())
		}
		for _, code := range c.codes {
			if !slices.Contains(codes(r), code) {
				t.Errorf("%s: %s missing in %v", c.name, code, codes(r))
			}
		}
	}
}

func regexpRemove(s, re string) string { return regexp.MustCompile(re).ReplaceAllString(s, "") }
