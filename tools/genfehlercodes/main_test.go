package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func buildSite(t *testing.T) *Site {
	t.Helper()
	s, err := build(os.DirFS("../../rules"), os.DirFS("../../site/src/fehlercodes"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestBuild(t *testing.T) {
	s := buildSite(t)
	byCode := map[string]*Rule{}
	for _, r := range s.Rules {
		byCode[r.Code] = r
	}
	if len(s.Rules) < 1500 {
		t.Errorf("only %d rules", len(s.Rules))
	}
	for _, code := range []string{"BR-DE-15", "BR-CO-10", "BR-S-08", "UBL-CR-646", "CII-SR-224", "PEPPOL-EN16931-R008", "BR-DEC-23", "BR-DE-23-a"} {
		if byCode[code] == nil {
			t.Errorf("no page for %s", code)
		}
	}
	for code := range byCode {
		if strings.HasPrefix(code, "FX-SCH-") {
			t.Errorf("page for structural FeRD check %s", code)
		}
	}

	r := byCode["BR-DE-15"]
	if !strings.Contains(r.Title, "Leitweg-ID") || !strings.Contains(string(r.Explain), "Leitweg-ID") {
		t.Errorf("BR-DE-15: hand-written text missing: %q", r.Title)
	}
	if len(r.Terms) == 0 || r.Terms[0].ID != "BT-10" || r.Terms[0].Name != "Buyer reference" {
		t.Errorf("BR-DE-15 terms = %+v", r.Terms)
	}
	if len(r.Scenarios) == 0 || r.Scenarios[0].Level != "error" || len(r.Tech) != 2 {
		t.Errorf("BR-DE-15 scenarios = %+v, tech = %d", r.Scenarios, len(r.Tech))
	}

	// customLevel of the KoSIT scenarios
	levels := map[string]string{}
	for _, sl := range byCode["BR-CL-23"].Scenarios {
		levels[sl.Scenario] = sl.Level
	}
	if levels["EN16931 XRechnung (UBL Invoice)"] != "warning" || levels["EN16931 (UBL Invoice)"] != "error" {
		t.Errorf("BR-CL-23 levels = %v", levels)
	}

	// Every rule outside ZUGFeRD EXTENDED has a German explanation (hand-written or template).
	for _, r := range s.Rules {
		if strings.HasPrefix(r.Code, "BR-FXEXT") {
			continue
		}
		if strings.Contains(string(r.Explain), "Was sie verlangt, steht im Regeltext oben") {
			t.Errorf("%s: no explanation", r.Code)
		}
	}
}

// No dashes (– —) in the German texts; the site uses none.
func TestNoDashes(t *testing.T) {
	s := buildSite(t)
	for _, r := range s.Rules {
		for _, txt := range []string{r.Title, string(r.Explain), string(r.Fix)} {
			if strings.ContainsAny(txt, "–—") {
				t.Errorf("%s: dash in %q", r.Code, txt)
			}
		}
	}
}

func TestWrite(t *testing.T) {
	s := buildSite(t)
	out := t.TempDir()
	if err := s.write(out); err != nil {
		t.Fatal(err)
	}
	page, err := os.ReadFile(filepath.Join(out, "fehlercodes", "BR-DE-15.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<title>BR-DE-15: `,
		`<link rel="canonical" href="https://xn--rechnungsprfer-qsb.eu/fehlercodes/BR-DE-15.html">`,
		`<h2>So beheben Sie BR-DE-15</h2>`,
		`"@type": "TechArticle"`,
		"<!--email_off-->", // Cloudflare must not hide example addresses
	} {
		if !strings.Contains(string(page), want) {
			t.Errorf("BR-DE-15.html: missing %s", want)
		}
	}
	// all links to error code pages point to existing pages
	linkRe := regexp.MustCompile(`href="/fehlercodes/([^"#]+)"`)
	files, _ := filepath.Glob(filepath.Join(out, "fehlercodes", "*.html"))
	for _, f := range files {
		data, _ := os.ReadFile(f)
		for _, m := range linkRe.FindAllStringSubmatch(string(data), -1) {
			if _, err := os.Stat(filepath.Join(out, "fehlercodes", m[1])); err != nil {
				t.Errorf("%s: broken link %s", filepath.Base(f), m[1])
			}
		}
	}
	var titles map[string]string
	if b, err := os.ReadFile(filepath.Join(out, "fehlercodes", "titel.json")); err != nil {
		t.Error(err)
	} else if err := json.Unmarshal(b, &titles); err != nil || len(titles) != len(s.Rules) || titles["BR-DE-15"] == "" {
		t.Errorf("titel.json: %d titles for %d rules, err %v", len(titles), len(s.Rules), err)
	}
	sm, _ := os.ReadFile(filepath.Join(out, "sitemap-fehlercodes.xml"))
	if n := strings.Count(string(sm), "<url>"); n != len(s.Rules)+1+2 {
		t.Errorf("sitemap has %d URLs, want %d", n, len(s.Rules)+3)
	}
}

func TestStructuralPages(t *testing.T) {
	s := buildSite(t)
	byCode := map[string]*Rule{}
	for _, r := range s.Rules {
		byCode[r.Code] = r
	}
	// UBL: XML example of the element, related rules on the same parent element
	r := byCode["UBL-CR-101"]
	if r == nil {
		t.Fatal("no UBL-CR-101")
	}
	if !strings.Contains(string(r.Fix), "&lt;cbc:LanguageID&gt;…&lt;/cbc:LanguageID&gt;  &lt;!-- entfernen --&gt;") {
		t.Errorf("UBL-CR-101: no XML example in %s", r.Fix)
	}
	if len(r.Related) == 0 {
		t.Error("UBL-CR-101: no related rules")
	}
	// CII: the ZUGFeRD field the element belongs to
	r = byCode["CII-SR-120"]
	if r == nil {
		t.Fatal("no CII-SR-120")
	}
	if !strings.Contains(string(r.Explain), "BT-147") {
		t.Errorf("CII-SR-120: no field in %s", r.Explain)
	}
	// EXTENDED field: note, including that XRechnung does not allow it
	r = byCode["CII-SR-002"]
	if e := string(r.Explain); !strings.Contains(e, "BT-X-1 (Test Indicator).") || !strings.Contains(e, "XRechnung ist EXTENDED nicht zulässig") {
		t.Errorf("CII-SR-002: %s", e)
	}
	// EXTENDED group element with part number -000 (BT-X-6-000)
	if e := string(byCode["CII-SR-033"].Explain); !strings.Contains(e, "BT-X-6 ") || strings.Contains(e, "nicht zum Profil EXTENDED") {
		t.Errorf("CII-SR-033: %s", e)
	}
	// group elements carry the ID of their first child in fields.tsv
	// (BT-10-00 = ApplicableHeaderTradeAgreement): not the term itself
	for _, code := range []string{"CII-SR-279", "CII-SR-450", "CII-SR-455"} {
		for _, tm := range byCode[code].Terms {
			if tm.ID == "BT-10" || tm.ID == "BG-0" || strings.HasPrefix(tm.Name, "Grouping") {
				t.Errorf("%s: wrong term %+v", code, tm)
			}
		}
		if strings.Contains(string(byCode[code].Explain), "BT-10") {
			t.Errorf("%s mentions BT-10: %s", code, byCode[code].Explain)
		}
	}
	for _, r := range s.Rules {
		for i := 1; i < len(r.Terms); i++ {
			if naturalLess(r.Terms[i].ID, r.Terms[i-1].ID) {
				t.Errorf("%s: terms not sorted: %+v", r.Code, r.Terms)
				break
			}
		}
		seen := map[*Rule]bool{}
		for _, o := range r.Related {
			if seen[o] {
				t.Errorf("%s: %s twice in related rules", r.Code, o.Code)
			}
			seen[o] = true
		}
	}
	// distinct content: structural pages should not repeat another page's text
	seen := map[string]string{}
	dup := 0
	for _, r := range s.Rules {
		if !r.Group.Own {
			continue
		}
		k := string(r.Explain) + string(r.Fix)
		if o, ok := seen[k]; ok {
			dup++
			if dup <= 5 {
				t.Logf("same text: %s and %s", o, r.Code)
			}
		}
		seen[k] = r.Code
	}
	if dup > 50 {
		t.Errorf("%d structural pages repeat another page's text", dup)
	}
}

func TestXMLExample(t *testing.T) {
	got := xmlExample([]string{"/rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:IncludedSupplyChainTradeLineItem/ram:SpecifiedLineTradeAgreement"},
		[]string{"not(ram:GrossPriceProductTradePrice/ram:AppliedTradeAllowanceCharge/ram:ID)"})
	want := "```xml\n<ram:SpecifiedLineTradeAgreement>\n  <ram:GrossPriceProductTradePrice>\n    <ram:AppliedTradeAllowanceCharge>\n      <ram:ID>…</ram:ID>  <!-- entfernen -->\n    </ram:AppliedTradeAllowanceCharge>\n  </ram:GrossPriceProductTradePrice>\n</ram:SpecifiedLineTradeAgreement>\n```"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	attr := xmlExample([]string{"/ubl:Invoice | /cn:CreditNote"}, []string{"not(cbc:UBLVersionID/@schemeID)"})
	if !strings.Contains(attr, `<cbc:UBLVersionID schemeID="…">…</cbc:UBLVersionID>  <!-- Attribut schemeID entfernen -->`) {
		t.Errorf("attribute: got\n%s", attr)
	}
	if got := xmlExample([]string{"/x:A"}, []string{"not(x:B[1])"}); got != "" {
		t.Errorf("predicate: want no example, got %s", got)
	}
}
