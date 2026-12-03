package schematron

import (
	"os"
	"strings"
	"testing"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

var profiles = []string{"MINIMUM", "BASICWL", "BASIC", "EN16931", "EXTENDED"}

// Every expression of every shipped rule set must compile: this is the
// coverage test of the XPath engine against the real rules.
func TestLoadAllRuleSets(t *testing.T) {
	fsys := os.DirFS("../../rules/zugferd-2.5.2")
	for _, p := range profiles {
		s, err := Load(fsys, "paths/FACTUR-X_"+p+".xslt")
		if err != nil {
			t.Errorf("%s: %v", p, err)
			continue
		}
		asserts := 0
		for _, pt := range s.patterns {
			for _, r := range pt.rules {
				for _, in := range r.body {
					if in.test != nil {
						asserts++
					}
				}
			}
		}
		if s.location != locFullPath3 {
			t.Errorf("%s: wrapper location style not applied", p)
		}
		t.Logf("%s: %q, %d patterns, %d asserts/reports", p, s.Title, len(s.patterns), asserts)
	}
}

func TestRunMinimal(t *testing.T) {
	s, err := Load(os.DirFS("../../rules/zugferd-2.5.2"), "paths/FACTUR-X_EN16931.xslt")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../testdata/invoice-en16931.xml")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := xmltree.Parse(data, "invoice.xml")
	if err != nil {
		t.Fatal(err)
	}
	findings, err := s.Run(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) == 0 {
		t.Fatal("the skeleton invoice must violate rules")
	}
	var ids []string
	for _, f := range findings {
		ids = append(ids, f.ID)
		if f.Location == "" || !strings.HasPrefix(f.Location, "/rsm:CrossIndustryInvoice") {
			t.Errorf("finding %s has location %q", f.ID, f.Location)
		}
	}
	joined := strings.Join(ids, " ")
	t.Logf("%d findings: %s", len(findings), joined)
	// seller name (BR-06) is missing in the skeleton invoice
	found := false
	for _, f := range findings {
		if strings.Contains(f.Text, "[BR-06]") {
			found = true
		}
	}
	if !found {
		t.Error("expected BR-06 for the missing seller name")
	}
}
