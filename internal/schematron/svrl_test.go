package schematron

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

func key(f Finding) string {
	return strings.Join([]string{f.ID, f.Flag, f.Role, f.Location, fmt.Sprint(f.Report), strings.Join(strings.Fields(f.Test), " "), strings.Join(strings.Fields(f.Text), " ")}, "|")
}

// TestXSLTMatchesNative runs the FeRD rules both natively and through the
// XSLT processor (as KoSIT does) and requires identical findings, on the
// test invoices and, if $ZUGFERD_EXAMPLES is set, on all XML files below it.
func TestXSLTMatchesNative(t *testing.T) {
	fsys := os.DirFS("../../rules/zugferd-2.5.2")
	files := []string{"../../testdata/valid-en16931.xml", "../../testdata/invoice-en16931.xml", "../../testdata/kosit/broken.xml"}
	if dir := os.Getenv("ZUGFERD_EXAMPLES"); dir != "" {
		filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && strings.HasSuffix(p, ".xml") && !strings.Contains(p, "/attachments/") {
				files = append(files, p)
			}
			return err
		})
	}
	type pair struct {
		native *Schema
		viaX   *XSLT
	}
	rules := map[string]pair{}
	for _, p := range profiles {
		n, err := Load(fsys, "paths/FACTUR-X_"+p+".xslt")
		if err != nil {
			t.Fatal(err)
		}
		x, err := LoadXSLT(fsys, "paths/FACTUR-X_"+p+".xslt")
		if err != nil {
			t.Fatal(err)
		}
		rules[p] = pair{n, x}
	}
	var tNative, tXSLT time.Duration
	compared := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := xmltree.Parse(data, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range profiles {
			// run each file only against its own profile's rules
			id := strings.ToLower(string(data))
			own := map[string]bool{
				"MINIMUM": strings.Contains(id, ":minimum<"), "BASICWL": strings.Contains(id, ":basicwl<"),
				"BASIC": strings.Contains(id, "1p0:basic<") || strings.Contains(id, "2p0:basic<"), "EXTENDED": strings.Contains(id, ":extended<"),
				"EN16931": strings.Contains(id, ">urn:cen.eu:en16931:2017<"),
			}[p]
			if !own {
				continue
			}
			start := time.Now()
			a, err := rules[p].native.Run(doc)
			tNative += time.Since(start)
			if err != nil {
				t.Fatalf("%s native: %v", f, err)
			}
			start = time.Now()
			b, err := rules[p].viaX.Run(doc)
			tXSLT += time.Since(start)
			if err != nil {
				t.Fatalf("%s xslt: %v", f, err)
			}
			ka, kb := make([]string, len(a)), make([]string, len(b))
			for i := range a {
				ka[i] = key(a[i])
			}
			for i := range b {
				kb[i] = key(b[i])
			}
			slices.Sort(ka)
			slices.Sort(kb)
			if !slices.Equal(ka, kb) {
				t.Errorf("%s (%s): native %d findings, xslt %d\n  native %q\n  xslt   %q", filepath.Base(f), p, len(a), len(b), ka, kb)
			}
			compared++
		}
	}
	t.Logf("%d documents compared; native %v, xslt %v", compared, tNative.Round(time.Millisecond), tXSLT.Round(time.Millisecond))
}
