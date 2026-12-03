package engine_test

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ExtremTechniker/einvoice-validator/internal/engine"
	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
	"github.com/ExtremTechniker/einvoice-validator/rules"
)

// TestAgainstKoSIT validates every XML below the directories in $EXAMPLES
// (separated by ':'; e.g. the Beispiele folder of the FeRD release and the
// instances of the KoSIT XRechnung testsuite) with the built-in
// configurations and with the KoSIT validator ($KOSIT_JAR), and requires
// the same VARL report (whole report incl. HTML, except engine name and
// time). KoSIT runs once per configuration; the expected report is the one
// of the first configuration with a matching scenario, which is the
// precedence rule of LoadAll. Skipped unless both variables are set; needs
// java. $ZUGFERD_EXAMPLES is accepted as well.
//
//	KOSIT_JAR=~/Downloads/validator-1.6.3-standalone.jar EXAMPLES=/tmp/Beispiele:/tmp/testsuite go test ./internal/engine -run KoSIT -v
func TestAgainstKoSIT(t *testing.T) {
	jar := os.Getenv("KOSIT_JAR")
	examples := strings.Trim(os.Getenv("EXAMPLES")+string(filepath.ListSeparator)+os.Getenv("ZUGFERD_EXAMPLES"), string(filepath.ListSeparator))
	if jar == "" || examples == "" {
		t.Skip("set KOSIT_JAR and EXAMPLES")
	}
	var files []string
	for _, dir := range filepath.SplitList(examples) {
		err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.EqualFold(filepath.Ext(p), ".xml") && !strings.Contains(p, string(filepath.Separator)+"attachments"+string(filepath.Separator)) {
				files = append(files, p)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(files) == 0 {
		t.Fatal("no XML files found")
	}

	// KoSIT names reports after the input file, so give every input a unique name.
	in := t.TempDir()
	names := map[string]string{}
	for i, f := range files {
		name := fmt.Sprintf("%04d.xml", i)
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(in, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
		names[name] = f
	}
	var outs []string
	for _, c := range rules.Builtin() {
		rulesDir, _ := filepath.Abs("../../rules/" + c.Name)
		out := t.TempDir()
		outs = append(outs, out)
		args := []string{"-jar", jar, "-s", filepath.Join(rulesDir, c.Scenarios), "-r", rulesDir, "-o", out}
		for name := range names {
			args = append(args, filepath.Join(in, name))
		}
		if b, err := exec.Command("java", args...).CombinedOutput(); err != nil {
			// exit code != 0 only means "some document rejected"; a missing report is caught below
			t.Logf("kosit %s: %v (%d bytes output)", c.Name, err, len(b))
		}
	}
	var sources []engine.Source
	for _, c := range rules.Builtin() {
		sources = append(sources, engine.Source{FS: c.FS, Scenarios: c.Scenarios})
	}
	eng, err := engine.LoadAll(sources...)
	if err != nil {
		t.Fatal(err)
	}

	same := 0
	for name, src := range names {
		rel := src
		report := strings.TrimSuffix(name, ".xml") + "-report.xml"
		var k varl
		var want []byte
		for i, out := range outs {
			b, err := os.ReadFile(filepath.Join(out, report))
			if err != nil {
				t.Errorf("%s: %v", rel, err)
				continue
			}
			v, err := readVARL(filepath.Join(out, report))
			if err != nil {
				t.Errorf("%s: %v", rel, err)
				continue
			}
			if i == 0 || (k.scenario == "" && v.scenario != "") {
				k, want = v, b
			}
		}
		if want == nil {
			continue
		}
		data, _ := os.ReadFile(src)
		// same document reference as KoSIT, so the reports can be compared whole
		r, err := eng.Validate(context.Background(), data, filepath.Join(in, name))
		if err != nil {
			t.Fatal(err)
		}
		if r.VARL == nil {
			t.Fatalf("%s: no report from the report stylesheet", rel)
		}
		wantDoc, err := xmltree.Parse(want, "")
		if err != nil {
			t.Fatal(err)
		}
		if !utf8.Valid(data) {
			// binary input: KoSIT hashes the input after reading it as text
			blankHash(wantDoc.Element())
			blankHash(r.VARL.Element())
		}
		if d := treeDiff(normalize(wantDoc.Element()), normalize(r.VARL.Element()), "/"); d != "" {
			t.Errorf("%s: VARL report differs from KoSIT: %s", rel, d)
			continue
		}
		if k.accept != r.Accepted || k.scenario != r.Scenario {
			t.Errorf("%s: kosit accept=%t scenario=%q, go accept=%t scenario=%q", rel, k.accept, k.scenario, r.Accepted, r.Scenario)
			continue
		}
		same++
	}
	t.Logf("%d of %d documents identical to KoSIT", same, len(names))
}

func blankHash(n *xmltree.Node) {
	for _, c := range n.ChildElements() {
		if c.Local == "hashValue" {
			c.Children = nil
		}
		blankHash(c)
	}
}

type varl struct {
	accept   bool
	scenario string
	messages []string
}

func readVARL(file string) (varl, error) {
	f, err := os.Open(file)
	if err != nil {
		return varl{}, err
	}
	defer f.Close()
	var v varl
	var path []string
	dec := xml.NewDecoder(f)
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			path = append(path, t.Name.Local)
			switch {
			case t.Name.Local == "accept" && slices.Contains(path, "assessment"):
				v.accept = true
			case t.Name.Local == "message" && !slices.Contains(path, "assessment"):
				var code, level, loc string
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "code":
						code = a.Value
					case "level":
						level = a.Value
					case "xpathLocation":
						loc = a.Value
					}
				}
				v.messages = append(v.messages, code+"|"+level+"|"+loc)
			}
		case xml.EndElement:
			path = path[:len(path)-1]
		case xml.CharData:
			if len(path) >= 3 && path[len(path)-1] == "name" && path[len(path)-2] == "scenario" && path[len(path)-3] == "scenarioMatched" {
				v.scenario += strings.TrimSpace(string(t))
			}
		}
	}
	slices.Sort(v.messages)
	return v, nil
}

var (
	isoTime    = regexp.MustCompile(`\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(\.\d+)?([+-]\d\d:\d\d|Z)`)
	germanTime = regexp.MustCompile(`\d{1,2}\.\d{1,2}\.\d{4} \d{1,2}:\d\d:\d\d`)
)

// normalize blanks what legitimately differs between two runs: engine name
// and time of validation (also where the HTML report repeats them).
func normalize(n *xmltree.Node) *xmltree.Node {
	var walk func(n *xmltree.Node, parent string)
	walk = func(n *xmltree.Node, parent string) {
		for _, c := range n.Children {
			switch c.Kind {
			case xmltree.TextNode:
				v := isoTime.ReplaceAllString(c.Value, "TIME")
				v = germanTime.ReplaceAllString(v, "TIME")
				if parent == "name" && n.Parent != nil && n.Parent.Local == "engine" {
					v = "ENGINE"
				}
				if strings.HasPrefix(strings.TrimSpace(v), "Dieser Prüfbericht wurde erstellt mit") || strings.HasPrefix(v, "KoSIT Validator") || strings.HasPrefix(v, engine.EngineName) {
					v = "ENGINE"
				}
				c.Value = v
			case xmltree.ElementNode:
				walk(c, c.Local)
			}
		}
	}
	walk(n, n.Local)
	return n
}

// treeDiff compares element names, attributes and text; whitespace-only text
// (indentation) and comments are ignored.
func treeDiff(a, b *xmltree.Node, path string) string {
	if a.Space != b.Space || a.Local != b.Local {
		return fmt.Sprintf("%s: element {%s}%s vs {%s}%s", path, a.Space, a.Local, b.Space, b.Local)
	}
	path += a.Local
	attrs := func(n *xmltree.Node) []string {
		var out []string
		for _, at := range n.Attrs {
			out = append(out, "{"+at.Space+"}"+at.Local+"="+at.Value)
		}
		slices.Sort(out)
		return out
	}
	if x, y := attrs(a), attrs(b); !slices.Equal(x, y) {
		return fmt.Sprintf("%s: attributes\n  want %v\n  got  %v", path, x, y)
	}
	kids := func(n *xmltree.Node) []*xmltree.Node {
		var out []*xmltree.Node
		for _, c := range n.Children {
			if c.Kind == xmltree.TextNode && strings.TrimSpace(c.Value) == "" || c.Kind == xmltree.CommentNode {
				continue
			}
			out = append(out, c)
		}
		return out
	}
	ka, kb := kids(a), kids(b)
	for i := 0; i < len(ka) || i < len(kb); i++ {
		if i >= len(ka) || i >= len(kb) {
			return fmt.Sprintf("%s: %d vs %d children", path, len(ka), len(kb))
		}
		x, y := ka[i], kb[i]
		if x.Kind != y.Kind {
			return fmt.Sprintf("%s child %d: kind %v vs %v", path, i, x.Kind, y.Kind)
		}
		if x.Kind == xmltree.TextNode {
			if x.Value != y.Value {
				return fmt.Sprintf("%s text %d:\n  want %q\n  got  %q", path, i, x.Value, y.Value)
			}
			continue
		}
		if d := treeDiff(x, y, path+"/"); d != "" {
			return d
		}
	}
	return ""
}
