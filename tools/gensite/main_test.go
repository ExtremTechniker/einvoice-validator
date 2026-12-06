package main

import (
	"os"
	"path/filepath"
	"regexp"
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
    {"file": "404.html", "languages": ["de"]}
  ],
  "sitemap_extra": ["/llms.txt"]
}`,
		"i18n/de.json":      `{"hello": "Hallo", "only": "Nur deutsch", "link": "<a href=\"{{url ` + "`/info.html`" + `}}\">Info</a>", "js.ready": "Fertig {n}"}`,
		"i18n/en.json":      `{"hello": "Hello", "js.ready": "Done {n}"}`,
		"i18n/fr.json":      `{}`,
		"i18n/de/long.html": "<p>Lang</p>\n",
		"pages/_parts.html": `{{define "nav"}}{{range .Alternates}}[{{.Lang.Code}} {{.URL}}{{if .Current}} *{{end}}]{{end}}{{end}}`,
		"pages/index.html":  `<html lang="{{.Lang.Code}}"><meta name="robots" content="{{robots "index"}}">{{hreflang}}{{t "hello"}}|{{t "link"}}|<div{{langOf "only"}}>{{t "only"}}</div>|{{t "long"}}|{{template "nav" .}}|{{abs "/"}}|{{json .Lang.BCP47}}`,
		"pages/info.html":   `{{.Path}}`,
		"pages/404.html":    `{{template "nav" .}}`,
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
	if got := read(t, filepath.Join(out, "404.html")); got != "[de /404.html *][en /en/]" {
		t.Errorf("404.html switcher = %q (en has no 404: link to its home)", got)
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

	if got := s.Missing("en"); strings.Join(got, ",") != "link,long,only" {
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
	// most likely a renamed key.
	for code, msgs := range s.Messages {
		for k := range msgs {
			if _, ok := s.Messages[s.Config.Default][k]; !ok {
				t.Errorf("i18n/%s: %q fehlt in %s", code, k, s.Config.Default)
			}
		}
	}
}
