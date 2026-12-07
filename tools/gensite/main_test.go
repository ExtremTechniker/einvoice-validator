package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestBuild(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"i18n/config.json": `{
  "base_url": "https://example.org", "default": "de",
  "languages": [
    {"code": "de", "name": "Deutsch", "bcp47": "de-DE"},
    {"code": "en", "name": "English", "bcp47": "en", "published": true},
    {"code": "fr", "name": "Français", "bcp47": "fr"}
  ],
  "pages": [
    {"file": "index.html", "sitemap": true},
    {"file": "info.html", "sitemap": true},
    {"file": "legal.html", "sitemap": true, "main": "legal.body"},
    {"file": "404.html", "languages": ["de"], "error": true}
  ],
  "sitemap_extra": ["/llms.txt"]
}`,
		"i18n/de.json":      `{"hello": "Hallo", "only": "Nur deutsch", "link": "<a href=\"{{url ` + "`/info.html`" + `}}\">Info</a>", "js.ready": "Fertig {n}", "legal.body": "Recht", "q": "a \"b\" <c> & d's"}`,
		"i18n/en.json":      `{"hello": "Hello", "js.ready": "Done {n}"}`,
		"i18n/fr.json":      `{}`,
		"i18n/de/long.html": "<p>Lang</p>\n",
		"pages/_parts.html": `{{define "nav"}}{{range .Alternates}}[{{.Lang.Code}} {{.URL}}{{if .Current}} *{{end}}]{{end}}{{end}}`,
		"pages/index.html":  `<html lang="{{.Lang.Code}}"><meta name="robots" content="{{robots "index"}}">{{hreflang}}{{t "hello"}}|{{t "link"}}|<div{{langOf "only"}}>{{t "only"}}</div>|{{t "long"}}|{{template "nav" .}}|{{abs "/"}}|{{json .Lang.BCP47}}`,
		"pages/info.html":   `{{.Path}}`,
		"pages/404.html":    `{{template "nav" .}}`,
		"pages/legal.html":  `<link rel="canonical" href="{{.BaseURL}}{{.Canonical}}">{{hreflang}}<meta name="robots" content="{{robots "index"}}"><i title="{{attr "q"}}"></i>{{json (t "q")}}`,
	})
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "dist")
	if err := s.Build(out); err != nil {
		t.Fatal(err)
	}

	de := read(t, filepath.Join(out, "index.html"))
	for _, want := range []string{
		`<html lang="de">`, `content="index"`, `Hallo|<a href="/info.html">Info</a>|<div>Nur deutsch</div>|<p>Lang</p>|`,
		`<link rel="alternate" hreflang="de" href="https://example.org/">`,
		`<link rel="alternate" hreflang="en" href="https://example.org/en/">`,
		`<link rel="alternate" hreflang="x-default" href="https://example.org/">`,
		`[de / *][en /en/]|https://example.org/|"de-DE"`,
	} {
		if !strings.Contains(de, want) {
			t.Errorf("de/index.html lacks %q:\n%s", want, de)
		}
	}
	if strings.Contains(de, "/fr/") {
		t.Errorf("draft language fr linked from de/index.html:\n%s", de)
	}

	en := read(t, filepath.Join(out, "en", "index.html"))
	for _, want := range []string{`<html lang="en">`, `Hello|<a href="/en/info.html">Info</a>|<div lang="de-DE">Nur deutsch</div>`, `[de /][en /en/ *]`, `https://example.org/en/|"en"`} {
		if !strings.Contains(en, want) {
			t.Errorf("en/index.html lacks %q:\n%s", want, en)
		}
	}

	fr := read(t, filepath.Join(out, "fr", "index.html"))
	if !strings.Contains(fr, `content="noindex, follow"`) || strings.Contains(fr, "hreflang=") {
		t.Errorf("draft fr/index.html must be noindex without hreflang:\n%s", fr)
	}
	if !strings.Contains(fr, "[fr /fr/ *]") {
		t.Errorf("draft fr/index.html should list itself in the switcher:\n%s", fr)
	}

	if got := read(t, filepath.Join(out, "en", "info.html")); got != "/en/info.html" {
		t.Errorf("en/info.html = %q", got)
	}
	if _, err := os.Stat(filepath.Join(out, "en", "404.html")); err == nil {
		t.Error("404.html is only for de")
	}
	if got := read(t, filepath.Join(out, "404.html")); got != "[de / *][en /en/]" {
		t.Errorf("404.html switcher = %q (error page: link to the home pages)", got)
	}

	// legal.html has its main text only in German: in English it is built
	// (with the German text) but noindex, canonical to the German page and
	// neither in hreflang nor in the sitemap.
	legalDE := read(t, filepath.Join(out, "legal.html"))
	for _, want := range []string{
		`<link rel="canonical" href="https://example.org/legal.html"><link rel="alternate" hreflang="de" href="https://example.org/legal.html">`,
		`<link rel="alternate" hreflang="x-default"`, `content="index"`,
		// attr masks for attributes, json for scripts (no "</script>").
		`<i title="a &#34;b&#34; &lt;c&gt; &amp; d's"></i>"a \"b\" \u003cc\u003e \u0026 d's"`,
	} {
		if !strings.Contains(legalDE, want) {
			t.Errorf("legal.html lacks %q:\n%s", want, legalDE)
		}
	}
	if strings.Contains(legalDE, `hreflang="en"`) {
		t.Errorf("legal.html: hreflang for the untranslated en page:\n%s", legalDE)
	}
	legalEN := read(t, filepath.Join(out, "en", "legal.html"))
	if !strings.HasPrefix(legalEN, `<link rel="canonical" href="https://example.org/legal.html"><meta name="robots" content="noindex, follow">`) {
		t.Errorf("en/legal.html must be noindex with canonical to de, without hreflang:\n%s", legalEN)
	}

	js := read(t, filepath.Join(out, "assets", "i18n", "en.js"))
	if !strings.Contains(js, `"ready": "Done {n}"`) || !strings.Contains(js, `prefix: "/en"`) {
		t.Errorf("assets/i18n/en.js:\n%s", js)
	}

	sm := read(t, filepath.Join(out, "sitemap-seiten.xml"))
	for _, want := range []string{"<loc>https://example.org/en/info.html</loc>", `hreflang="en" href="https://example.org/en/"`, "<loc>https://example.org/llms.txt</loc>"} {
		if !strings.Contains(sm, want) {
			t.Errorf("sitemap lacks %q:\n%s", want, sm)
		}
	}
	if strings.Contains(sm, "/fr/") {
		t.Errorf("sitemap lists the draft language:\n%s", sm)
	}
	if strings.Contains(sm, "/en/legal.html") || !strings.Contains(sm, "<loc>https://example.org/legal.html</loc>") {
		t.Errorf("sitemap: legal.html only in German:\n%s", sm)
	}

	writeFiles(t, out, map[string]string{"sitemap-extra.xml": "<urlset/>"})
	if err := s.WriteSitemapIndex(out); err != nil {
		t.Fatal(err)
	}
	idx := read(t, filepath.Join(out, "sitemap.xml"))
	for _, want := range []string{"<loc>https://example.org/sitemap-extra.xml</loc>", "<loc>https://example.org/sitemap-seiten.xml</loc>"} {
		if !strings.Contains(idx, want) {
			t.Errorf("sitemap.xml lacks %q:\n%s", want, idx)
		}
	}

	if got := s.Missing("en"); strings.Join(got, ",") != "link,long,only,q" {
		t.Errorf("Missing(en) = %v", got)
	}
}

func TestMissingDefaultText(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"i18n/config.json": `{"base_url": "https://example.org", "default": "de", "languages": [{"code": "de"}], "pages": [{"file": "index.html"}]}`,
		"i18n/de.json":     `{}`,
		"pages/index.html": `{{t "nope"}}`,
	})
	s, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Build(filepath.Join(dir, "dist")); err == nil || !strings.Contains(err.Error(), `"nope"`) {
		t.Fatalf("want an error for the missing text, got %v", err)
	}
}

// Links to a page of this site (not to files like /assets/… or /lizenzen/…).
var pageLink = regexp.MustCompile(`<a [^>]*href="(/[^"]*)"[^>]*>`)

// The real website builds, every text it uses exists in German, and pages in
// other languages link to pages of their own language (except language links,
// which carry hreflang).
func TestSite(t *testing.T) {
	s, err := Load(filepath.Join("..", "..", "site"))
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := s.Build(out); err != nil {
		t.Fatal(err)
	}
	for _, l := range s.Config.Languages {
		if l.Prefix == "" {
			continue
		}
		for _, p := range s.Config.Pages {
			if !p.In(l.Code) || !strings.HasSuffix(p.File, ".html") {
				continue
			}
			body := read(t, filepath.Join(out, l.Code, p.File))
			for _, m := range pageLink.FindAllStringSubmatch(body, -1) {
				href := m[1]
				if strings.Contains(m[0], "hreflang=") || strings.HasPrefix(href, l.Prefix+"/") ||
					strings.HasPrefix(href, "/lizenzen/") || strings.HasPrefix(href, "/assets/") || strings.HasPrefix(href, "/samples/") {
					continue
				}
				t.Errorf("%s/%s: Link auf %s (Standardsprache) ohne hreflang: %s", l.Code, p.File, href, m[0])
			}
		}
	}
	// Texts in a language that the default language lacks are never shown:
	// most likely a renamed key. Placeholders ({name}) and template commands
	// ({{url …}}) must be the same as in the default language.
	def := s.Messages[s.Config.Default]
	for code, msgs := range s.Messages {
		for k, v := range msgs {
			d, ok := def[k]
			if !ok {
				t.Errorf("i18n/%s: %q fehlt in %s", code, k, s.Config.Default)
				continue
			}
			for _, re := range []*regexp.Regexp{placeholder, command} {
				if a, b := sortedMatches(re, d), sortedMatches(re, v); a != b {
					t.Errorf("i18n/%s: %q hat %s, %s hat %s", code, k, b, s.Config.Default, a)
				}
			}
		}
	}

	// sw.js keeps the pages of every published language offline; each must
	// have been built, or the service worker's install (cache.addAll) fails.
	sw := read(t, filepath.Join(out, "sw.js"))
	urls := regexp.MustCompile(`(?s)const SHELL_URLS = \[(.*?)\];`).FindStringSubmatch(sw)
	if urls == nil {
		t.Fatalf("sw.js: SHELL_URLS fehlt:\n%s", sw)
	}
	for _, want := range []string{`"/en/app.html"`, `"/en/"`, `"/app.html"`, `"/assets/i18n/en.js?v=__VERSION__"`} {
		if !strings.Contains(urls[1], want) {
			t.Errorf("sw.js: SHELL_URLS ohne %s", want)
		}
	}
	for _, m := range regexp.MustCompile(`"(/[^"?]*)"`).FindAllStringSubmatch(urls[1], -1) {
		u := m[1]
		if strings.HasPrefix(u, "/icons/") || strings.HasPrefix(u, "/samples/") || u == "/favicon.svg" {
			continue // from static/ or build.sh
		}
		if _, err := os.Stat(filepath.Join("../../site/static", filepath.FromSlash(u))); err == nil {
			continue // a German-only page from static/ (XRechnung viewer)
		}
		if strings.HasSuffix(u, "/") {
			u += "index.html"
		}
		if _, err := os.Stat(filepath.Join(out, filepath.FromSlash(u))); err != nil {
			t.Errorf("sw.js: %s wurde nicht gebaut", m[1])
		}
	}
	if strings.Contains(sw, `"/es"`) {
		t.Errorf("sw.js: Entwurfssprache in PREFIXES:\n%s", sw)
	}
}

var (
	placeholder = regexp.MustCompile(`\{\w+\}`)
	command     = regexp.MustCompile(`\{\{.*?\}\}`)
)

func sortedMatches(re *regexp.Regexp, s string) string {
	m := re.FindAllString(s, -1)
	slices.Sort(m)
	return strings.Join(m, " ")
}
