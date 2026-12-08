// Command genfehlercodes writes one web page per validation rule (error code)
// of the built-in rule sets into the website: what the rule means, how to fix
// it, which invoice fields and scenarios it concerns, and the rule as it is
// checked (context and XPath test). Plus an overview and sitemap-fehlercodes.xml.
//
//	go run ./tools/genfehlercodes -out site/dist
//
// The German explanations come from site/src/fehlercodes/*.md (hand-written)
// or, for families of uniform rules (VAT categories, decimals, UBL/CII syntax
// rules), from templates in families.go. The page templates are
// site/src/fehlercodes/templates.html (Tailwind scans that directory).
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const baseURL = "https://xn--rechnungsprfer-qsb.eu"

func main() {
	rulesDir := flag.String("rules", "rules", "directory with the rule configurations")
	srcDir := flag.String("src", "site/src/fehlercodes", "directory with templates.html and the explanations (*.md)")
	out := flag.String("out", "site/dist", "website output directory")
	flag.Parse()
	site, err := build(os.DirFS(*rulesDir), os.DirFS(*srcDir))
	if err != nil {
		fmt.Fprintln(os.Stderr, "genfehlercodes:", err)
		os.Exit(1)
	}
	if err := site.write(*out); err != nil {
		fmt.Fprintln(os.Stderr, "genfehlercodes:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "fehlercodes: %d pages (%d hand-written)\n", len(site.Rules), site.Handwritten)
}

// Rule is one error code with everything shown on its page.
type Rule struct {
	Code      string
	Title     string
	Explain   template.HTML
	Fix       template.HTML
	Texts     []string // original rule texts (distinct)
	Terms     []Term
	Scenarios []ScenarioLevel
	Levels    []string // distinct levels, most severe first
	Sets      []string // rule sets (EN 16931 (UBL), XRechnung 3.0.2 (CII), …)
	Sources   []string // publishers: CEN, KoSIT, FeRD
	Tech      []Tech
	Group     *group
	Related   []*Rule
	Prev      *Rule
	Next      *Rule
	Desc      string // meta description

	parent string // structural rules: path of the parent element (for Related)
}

type Term struct{ ID, Name string }

type ScenarioLevel struct{ Scenario, Level string }

type Tech struct {
	Syntax  string
	Sets    []string
	Context string
	Test    string
}

type Site struct {
	Rules       []*Rule
	Groups      []*GroupPage
	Handwritten int
	tmpl        *template.Template
}

type GroupPage struct {
	*group
	Rules []*Rule
}

var termRe = regexp.MustCompile(`\b(?:BT|BG)-(?:DEX-|X-)?\d+\b`)

func build(rulesFS, srcFS fs.FS) (*Site, error) {
	hand, err := loadContent(srcFS)
	if err != nil {
		return nil, err
	}
	names, err := loadTermNames(rulesFS, "zugferd-2.5.2/fields.tsv")
	if err != nil {
		return nil, err
	}
	fields, err := loadFields(rulesFS, "zugferd-2.5.2/fields.tsv")
	if err != nil {
		return nil, err
	}

	byCode := map[string]*Rule{}
	asserts := map[string][]assertion{}
	scen := map[string]map[string]string{} // code -> scenario -> level
	var scenOrder []string
	for _, dir := range []string{"xrechnung-3.0.2", "zugferd-2.5.2"} {
		sub, err := fs.Sub(rulesFS, dir)
		if err != nil {
			return nil, err
		}
		scenarios, byFile, err := loadConfig(sub)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", dir, err)
		}
		for _, sc := range scenarios {
			scenOrder = append(scenOrder, sc.name)
			for file := range sc.files {
				for _, a := range byFile[file] {
					if skipCode(a.id) {
						continue
					}
					l := level(a.flag)
					if c, ok := sc.custom[a.id]; ok {
						l = level(c)
					}
					if scen[a.id] == nil {
						scen[a.id] = map[string]string{}
					}
					// several assertions with one ID in a scenario: the most severe counts
					if old, ok := scen[a.id][sc.name]; !ok || levelOrder[l] < levelOrder[old] {
						scen[a.id][sc.name] = l
					}
				}
			}
		}
		for _, list := range byFile {
			for _, a := range list {
				if !skipCode(a.id) {
					asserts[a.id] = append(asserts[a.id], a)
				}
			}
		}
	}

	for code, list := range asserts {
		if len(scen[code]) == 0 {
			continue // in a stylesheet no scenario runs
		}
		r := &Rule{Code: code, Group: groupOf(code)}
		seenText, seenSet, seenSrc, seenTerm := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
		tech := map[string]*Tech{}
		var techKeys []string
		sort.SliceStable(list, func(i, j int) bool { return setRank(list[i].file) < setRank(list[j].file) })
		for _, a := range list {
			if t := ruleText(a.text); t != "" && !seenText[t] {
				seenText[t] = true
				if len(r.Texts) == 0 { // the text of the first (KoSIT, then CEN) rule set
					r.Texts = append(r.Texts, t)
				}
				for _, id := range termRe.FindAllString(t, -1) {
					if !seenTerm[id] {
						seenTerm[id] = true
						r.Terms = append(r.Terms, Term{id, names[id]})
					}
				}
			}
			set, src := ruleSet(a.file)
			if !seenSet[set] {
				seenSet[set] = true
				r.Sets = append(r.Sets, set)
			}
			if src != "" && !seenSrc[src] {
				seenSrc[src] = true
				r.Sources = append(r.Sources, src)
			}
			key := syntaxOf(a.file) + "\x00" + a.context + "\x00" + a.test
			if tech[key] == nil {
				tech[key] = &Tech{Syntax: syntaxOf(a.file), Context: a.context, Test: a.test}
				techKeys = append(techKeys, key)
			}
			if !contains(tech[key].Sets, set) {
				tech[key].Sets = append(tech[key].Sets, set)
			}
		}
		for _, k := range techKeys {
			r.Tech = append(r.Tech, *tech[k])
		}
		sort.SliceStable(r.Terms, func(i, j int) bool { return naturalLess(r.Terms[i].ID, r.Terms[j].ID) })
		levels := map[string]bool{}
		for _, name := range scenOrder {
			if l, ok := scen[code][name]; ok {
				r.Scenarios = append(r.Scenarios, ScenarioLevel{name, l})
				levels[l] = true
			}
		}
		for _, l := range []string{"error", "warning", "information"} {
			if levels[l] {
				r.Levels = append(r.Levels, l)
			}
		}

		text := ""
		if len(r.Texts) > 0 {
			text = r.Texts[0]
		}
		var contexts, tests []string
		for _, t := range r.Tech {
			contexts = append(contexts, t.Context)
			tests = append(tests, t.Test)
		}
		c, ok := hand[code]
		switch {
		case ok:
		default:
			if c, ok = vatContent(code, text); ok {
				break
			}
			if c, ok = decContent(code, text); ok {
				break
			}
			if c, ok = syntaxContent(code, text, contexts, tests, levels); ok {
				break
			}
			c = genericContent(code, text, r.Sets)
		}
		if _, handwritten := hand[code]; !handwritten && r.Group.Own {
			// structural rules: what makes this page differ from its neighbours
			r.parent = parentKey(contexts, tests)
			if strings.HasPrefix(code, "CII-") {
				full := targetPath(contexts, tests)
				own, anc, known := ciiFields(full, fields)
				// only rules "element should not be present" get the note
				absent := len(tests) > 0 && notTestRe.MatchString(tests[0])
				enUsed := fields.en[predicateRe.ReplaceAllString(full, "")]
				if note := fieldNote(own, anc, known, enUsed); absent && note != "" {
					c.Explain += "\n\n" + note
					// the generic hint "maybe EXTENDED" is now answered above
					c.Fix = strings.Replace(c.Fix, "\n- Bei ZUGFeRD: Das Element ist evtl. nur im Profil EXTENDED zulässig. Für XRechnung oder das Profil EN 16931 muss es weg.", "", 1)
				}
				for _, t := range append(own, anc...) {
					if !seenTerm[t.ID] {
						seenTerm[t.ID] = true
						r.Terms = append(r.Terms, t)
					}
				}
				sort.SliceStable(r.Terms, func(i, j int) bool { return naturalLess(r.Terms[i].ID, r.Terms[j].ID) })
			}
			if ex := xmlExample(contexts, tests); ex != "" {
				c.Fix += "\n\nSo sieht die Stelle in der Rechnung aus:\n\n" + ex
			}
		}
		r.Title = c.Title
		r.Explain = template.HTML(c.Explain) // rendered below, once all codes are known
		r.Fix = template.HTML(c.Fix)
		byCode[code] = r
	}
	for code := range hand {
		if byCode[code] == nil {
			return nil, fmt.Errorf("explanation for unknown code %s", code)
		}
	}

	s := &Site{}
	for _, r := range byCode {
		s.Rules = append(s.Rules, r)
		if _, ok := hand[r.Code]; ok {
			s.Handwritten++
		}
	}
	sort.Slice(s.Rules, func(i, j int) bool { return naturalLess(s.Rules[i].Code, s.Rules[j].Code) })

	link := func(code string) bool { return byCode[code] != nil }
	for _, r := range s.Rules {
		rd := renderer{self: r.Code, link: link}
		explainMD := string(r.Explain)
		r.Explain = template.HTML(rd.render(explainMD))
		r.Fix = template.HTML(rd.render(string(r.Fix)))
		r.Desc = description(r, explainMD)
	}

	// groups, neighbours, related rules (same fields)
	for _, g := range groups {
		gp := &GroupPage{group: g}
		for _, r := range s.Rules {
			if r.Group == g {
				gp.Rules = append(gp.Rules, r)
			}
		}
		for i, r := range gp.Rules {
			if i > 0 {
				r.Prev = gp.Rules[i-1]
			}
			if i+1 < len(gp.Rules) {
				r.Next = gp.Rules[i+1]
			}
		}
		if len(gp.Rules) > 0 {
			s.Groups = append(s.Groups, gp)
		}
	}
	byTerm := map[string][]*Rule{}
	for _, r := range s.Rules {
		if r.Group.Own {
			continue // structural rules: too many, not helpful as "related"
		}
		for _, t := range r.Terms {
			byTerm[t.ID] = append(byTerm[t.ID], r)
		}
	}
	// structural rules: other rules on elements in the same parent element
	byParent := map[string][]*Rule{}
	for _, r := range s.Rules {
		if r.parent != "" {
			byParent[r.Group.Slug+"\x00"+r.parent] = append(byParent[r.Group.Slug+"\x00"+r.parent], r)
		}
	}
	for _, r := range s.Rules {
		if r.parent == "" {
			continue
		}
		seen := map[*Rule]bool{r: true, r.Prev: true, r.Next: true}
		for _, o := range byParent[r.Group.Slug+"\x00"+r.parent] {
			if !seen[o] && len(r.Related) < 6 {
				seen[o] = true
				r.Related = append(r.Related, o)
			}
		}
	}
	for _, r := range s.Rules {
		seen := map[*Rule]bool{r: true, r.Prev: true, r.Next: true}
		for _, o := range r.Related {
			seen[o] = true
		}
		for _, t := range r.Terms {
			if strings.HasPrefix(t.ID, "BG-") && len(r.Terms) > 1 {
				continue // groups are too broad
			}
			for _, o := range byTerm[t.ID] {
				if !seen[o] && len(r.Related) < 6 {
					seen[o] = true
					r.Related = append(r.Related, o)
				}
			}
		}
	}

	s.tmpl, err = template.New("templates.html").Funcs(template.FuncMap{
		"url":       pageURL,
		"abs":       func(p string) string { return baseURL + p },
		"levelName": levelName,
		"levelNote": levelNote,
		"join":      strings.Join,
		"has":       strings.Contains,
		"json":      jsonString,
		// Cloudflare Email Obfuscation (on for the address in the Impressum)
		// would hide example addresses in the explanations; html/template
		// drops ordinary comments, so the markers come from here.
		"emailOff": func(on bool) template.HTML {
			if on {
				return "<!--email_off-->"
			}
			return "<!--/email_off-->"
		},
	}).ParseFS(srcFS, "templates.html")
	if err != nil {
		return nil, err
	}
	return s, nil
}

// setRank orders the rule sets: national (KoSIT) and CEN rules before FeRD,
// so the texts and contexts shown first are those of XRechnung / EN 16931.
func setRank(file string) int {
	_, src := ruleSet(file)
	switch src {
	case "KoSIT":
		return 0
	case "CEN":
		return 1
	}
	return 2
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func levelName(l string) string {
	switch l {
	case "warning":
		return "Warnung"
	case "information":
		return "Hinweis"
	}
	return "Fehler"
}

func levelNote(l string) string {
	switch l {
	case "warning":
		return "wird angenommen, Hinweis klären"
	case "information":
		return "nur zur Information"
	}
	return "Rechnung wird abgelehnt"
}

var tagRe = regexp.MustCompile(`<[^>]+>|` + "`")

// description builds the meta description from the explanation (about 155 characters).
func description(r *Rule, explainMD string) string {
	first := strings.SplitN(strings.TrimSpace(explainMD), "\n\n", 2)[0]
	first = strings.ReplaceAll(first, "&nbsp;", "\u00a0")
	first = strings.Join(strings.Fields(tagRe.ReplaceAllString(first, "")), " ")
	first = regexp.MustCompile(`\*\*|\[|\]\([^)]*\)`).ReplaceAllString(first, "")
	d := r.Code + ": " + first
	const max = 150
	if rs := []rune(d); len(rs) > max {
		cut := max
		for cut > 100 && rs[cut] != ' ' {
			cut--
		}
		d = strings.TrimRight(string(rs[:cut]), ",;:") + " …"
	}
	return d + " Ursache und Lösung."
}

func jsonString(s string) template.JS {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '<':
			b.WriteString(`<`)
		case '>':
			b.WriteString(`>`)
		case '&':
			b.WriteString(`&`)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return template.JS(b.String())
}

func loadTermNames(fsys fs.FS, file string) (map[string]string, error) {
	f, err := fsys.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	names := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) >= 2 && names[cols[0]] == "" {
			names[cols[0]] = cols[1]
		}
	}
	return names, sc.Err()
}

// write renders all pages into out/fehlercodes and their sitemap out/sitemap-fehlercodes.xml.
func (s *Site) write(out string) error {
	dir := filepath.Join(out, "fehlercodes")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	render := func(name, file string, data any) error {
		var b bytes.Buffer
		if err := s.tmpl.ExecuteTemplate(&b, name, data); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		return os.WriteFile(filepath.Join(dir, file), b.Bytes(), 0o644)
	}
	if err := render("index", "index.html", s); err != nil {
		return err
	}
	urls := []string{"/fehlercodes/"}
	for _, g := range s.Groups {
		if g.Own {
			if err := render("group", g.Slug+".html", g); err != nil {
				return err
			}
			urls = append(urls, "/fehlercodes/"+g.Slug+".html")
		}
	}
	for _, r := range s.Rules {
		if err := render("rule", r.Code+".html", r); err != nil {
			return err
		}
		urls = append(urls, pageURL(r.Code))
	}
	if err := writeTitles(filepath.Join(dir, "titel.json"), s.Rules); err != nil {
		return err
	}
	return writeSitemap(filepath.Join(out, "sitemap-fehlercodes.xml"), urls)
}

// writeTitles writes {code: German title} for all rules; the XRechnung viewer
// shows these instead of the (English) rule texts.
func writeTitles(file string, rules []*Rule) error {
	m := make(map[string]string, len(rules))
	for _, r := range rules {
		m[r.Code] = r.Title
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return os.WriteFile(file, b, 0o644)
}

// writeSitemap writes the sitemap of the error code pages; sitemap.xml (a
// sitemap index, site/static) points to it. build.sh sets __RULES_DATE__ to
// the last commit that changed the rules, the texts or this generator.
func writeSitemap(file string, urls []string) error {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	for _, u := range urls {
		fmt.Fprintf(&b, "  <url><loc>%s%s</loc><lastmod>__RULES_DATE__</lastmod></url>\n", baseURL, u)
	}
	b.WriteString("</urlset>\n")
	return os.WriteFile(file, []byte(b.String()), 0o644)
}
