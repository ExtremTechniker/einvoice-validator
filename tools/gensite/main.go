// Command gensite erzeugt die mehrsprachigen Seiten der Website (site/) aus
// Vorlagen und Übersetzungsdateien.
//
//	site/i18n/config.json      Sprachen, Seiten, Basis-URL
//	site/i18n/<sprache>.json   Texte je Sprache (Schlüssel → Text, HTML erlaubt)
//	site/i18n/<sprache>/*.html lange Texte (Datei NAME.html = Schlüssel NAME)
//	site/pages/*               Vorlagen (text/template); _*.html enthalten nur
//	                           gemeinsame Bausteine ({{define}}) und werden nicht ausgegeben
//
// Jede Seite wird je Sprache geschrieben: die Standardsprache ins Wurzelverzeichnis
// (/impressum.html), jede weitere in ein Unterverzeichnis (/en/impressum.html).
// Fehlt ein Text in einer Sprache, steht dort der Text der Standardsprache; die
// Anzahl wird gemeldet (mit -strict ist das ein Fehler). Dazu kommen die Texte
// für JavaScript (Schlüssel js.*) als assets/i18n/<sprache>.js und die Sitemap
// der Seiten mit hreflang-Angaben (sitemap-seiten.xml). Mit -sitemap-index
// schreibt es stattdessen nur den Sitemap-Index (sitemap.xml über alle
// sitemap-*.xml im Ausgabeverzeichnis).
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"text/template"
)

func main() {
	site := flag.String("site", "site", "Verzeichnis der Website (enthält i18n/ und pages/)")
	out := flag.String("out", "site/dist", "Ausgabeverzeichnis")
	strict := flag.Bool("strict", false, "fehlende Übersetzungen sind ein Fehler")
	verbose := flag.Bool("v", false, "fehlende Übersetzungen einzeln auflisten")
	index := flag.Bool("sitemap-index", false, "nur den Sitemap-Index sitemap.xml über alle sitemap-*.xml in -out schreiben")
	flag.Parse()

	s, err := Load(*site)
	if err == nil && *index {
		err = s.WriteSitemapIndex(*out)
		if err == nil {
			return
		}
	} else if err == nil {
		err = s.Build(*out)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gensite:", err)
		os.Exit(1)
	}
	for _, l := range s.Config.Languages {
		missing := s.Missing(l.Code)
		if len(missing) == 0 {
			continue
		}
		fmt.Fprintf(os.Stderr, "gensite: %s: %d Texte fehlen, dort steht der Text in %s\n", l.Code, len(missing), s.Config.Default)
		if *verbose {
			for _, k := range missing {
				fmt.Fprintln(os.Stderr, "  ", k)
			}
		}
		if *strict {
			os.Exit(1)
		}
	}
}

// Config is site/i18n/config.json.
type Config struct {
	BaseURL   string     `json:"base_url"` // ohne abschließenden Schrägstrich
	Default   string     `json:"default"`  // Code der Standardsprache, ausgeliefert unter /
	Languages []Language `json:"languages"`
	Pages     []Page     `json:"pages"`
	// Weitere Adressen (ohne Sprache) für die Sitemap, z. B. /llms.txt.
	SitemapExtra []string `json:"sitemap_extra"`
}

type Language struct {
	Code     string `json:"code"`      // de, en: Verzeichnis, hreflang, Dateinamen
	Name     string `json:"name"`      // Name in der eigenen Sprache, für den Sprachumschalter
	BCP47    string `json:"bcp47"`     // de-DE: <html lang>, inLanguage, Manifest
	OGLocale string `json:"og_locale"` // de_DE: og:locale
	// Freigeschaltet: im Sprachumschalter, in hreflang und in der Sitemap.
	// Entwurfssprachen werden gebaut und sind erreichbar, aber mit noindex.
	// Die Standardsprache ist immer freigeschaltet.
	Published bool   `json:"published"`
	Prefix    string `json:"-"` // "" für die Standardsprache, sonst "/en"
}

type Page struct {
	File    string `json:"file"`    // Datei in pages/, zugleich Pfad in der Ausgabe
	Sitemap bool   `json:"sitemap"` // in sitemap-seiten.xml aufnehmen
	// Nur in diesen Sprachen ausgeben (leer: alle). Der Sprachumschalter führt
	// für fehlende Sprachen auf deren Startseite.
	Languages []string `json:"languages"`
	// Schlüssel des Hauptinhalts (z. B. datenschutz.body). Fehlt er in einer
	// Sprache, steht dort zwar der Text der Standardsprache, die Seite gilt
	// aber nicht als übersetzt: noindex, canonical auf die Fassung der
	// Standardsprache, nicht in hreflang und Sitemap.
	Main string `json:"main"`
	// Fehlerseite (404): der Sprachumschalter führt auf die Startseiten.
	Error bool `json:"error"`
	// Im Service Worker für die Offline-Nutzung vorhalten (je freigeschalteter Sprache).
	Offline bool `json:"offline"`
}

func (p Page) In(code string) bool {
	return len(p.Languages) == 0 || slices.Contains(p.Languages, code)
}

// URLPath is the address of the page without language prefix: index.html → /.
func (p Page) URLPath() string {
	if p.File == "index.html" {
		return "/"
	}
	if strings.HasSuffix(p.File, "/index.html") {
		return "/" + strings.TrimSuffix(p.File, "index.html")
	}
	return "/" + p.File
}

// Translated reports whether page p exists in language code with its own
// main text (see Page.Main).
func (s *Site) Translated(p Page, code string) bool {
	if !p.In(code) {
		return false
	}
	if p.Main == "" || code == s.Config.Default {
		return true
	}
	_, ok := s.Messages[code][p.Main]
	return ok
}

type Site struct {
	Dir      string
	Config   Config
	Messages map[string]map[string]string // Sprache → Schlüssel → Text
	used     map[string]map[string]bool   // Sprache → fehlende Schlüssel, die benutzt wurden
	partials []string                     // Dateien pages/_*.html
}

// Load reads config, translations and the list of partial templates.
func Load(dir string) (*Site, error) {
	s := &Site{Dir: dir, Messages: map[string]map[string]string{}, used: map[string]map[string]bool{}}
	b, err := os.ReadFile(filepath.Join(dir, "i18n", "config.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &s.Config); err != nil {
		return nil, fmt.Errorf("i18n/config.json: %w", err)
	}
	if s.lang(s.Config.Default) == nil {
		return nil, fmt.Errorf("i18n/config.json: Standardsprache %q fehlt in languages", s.Config.Default)
	}
	for i := range s.Config.Languages {
		l := &s.Config.Languages[i]
		if l.Code != s.Config.Default {
			l.Prefix = "/" + l.Code
		} else {
			l.Published = true
		}
		m, err := loadMessages(dir, l.Code)
		if err != nil {
			return nil, err
		}
		s.Messages[l.Code] = m
		s.used[l.Code] = map[string]bool{}
	}
	s.partials, err = filepath.Glob(filepath.Join(dir, "pages", "_*.html"))
	return s, err
}

func loadMessages(dir, code string) (map[string]string, error) {
	m := map[string]string{}
	name := filepath.Join(dir, "i18n", code+".json")
	b, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "i18n", code, "*.html"))
	for _, f := range files {
		key := strings.TrimSuffix(filepath.Base(f), ".html")
		if _, dup := m[key]; dup {
			return nil, fmt.Errorf("%s: Schlüssel %q steht auch in %s.json", f, key, code)
		}
		b, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		m[key] = strings.TrimSuffix(string(b), "\n")
	}
	return m, nil
}

func (s *Site) lang(code string) *Language {
	for i := range s.Config.Languages {
		if s.Config.Languages[i].Code == code {
			return &s.Config.Languages[i]
		}
	}
	return nil
}

// Text returns the text for key in language code and whether it is the
// default language's text standing in for a missing translation.
func (s *Site) Text(code, key string) (string, bool, error) {
	if t, ok := s.Messages[code][key]; ok {
		return t, false, nil
	}
	t, ok := s.Messages[s.Config.Default][key]
	if !ok {
		return "", false, fmt.Errorf("Text %q fehlt (auch in %s)", key, s.Config.Default)
	}
	s.used[code][key] = true
	return t, true, nil
}

// Missing lists the keys used while building that language code lacks.
func (s *Site) Missing(code string) []string {
	var keys []string
	for k := range s.used[code] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// URL puts a site path (/, /impressum.html, /#pruefen) into language l.
func (l Language) URL(p string) string {
	if l.Prefix == "" || !strings.HasPrefix(p, "/") || strings.HasPrefix(p, "//") {
		return p
	}
	return l.Prefix + p
}

// Alternate is one language version of the current page (published
// languages and the current one).
type Alternate struct {
	Lang    Language
	URL     string // Pfad, z. B. /en/impressum.html
	Current bool
}

// Data is what a template sees as ".".
type Data struct {
	Lang      Language
	Default   Language
	Languages []Language
	Page      Page
	Path      string // Adresse dieser Seite in dieser Sprache
	// Adresse für <link rel="canonical"> (Pfad): Path, bei einer Seite ohne
	// eigene Übersetzung (Page.Main) die Fassung der Standardsprache.
	Canonical  string
	Pages      []Page      // alle Seiten (für sw.js)
	Alternates []Alternate // alle Sprachen (Seite oder deren Startseite)
	BaseURL    string
}

func (s *Site) alternates(p Page, cur Language) []Alternate {
	var alts []Alternate
	for _, l := range s.Config.Languages {
		if !l.Published && l.Code != cur.Code {
			continue
		}
		target := "/"
		if p.In(l.Code) && !p.Error {
			target = p.URLPath()
		}
		alts = append(alts, Alternate{Lang: l, URL: l.URL(target), Current: l.Code == cur.Code})
	}
	return alts
}

func (s *Site) funcs(d *Data) template.FuncMap {
	return template.FuncMap{
		// Text in der Sprache der Seite (HTML, ungeprüft eingefügt). Ein Text
		// kann selbst Vorlagenbefehle enthalten, etwa {{url `/impressum.html`}}.
		"t": func(key string) (string, error) {
			t, _, err := s.Text(d.Lang.Code, key)
			if err != nil || !strings.Contains(t, "{{") {
				return t, err
			}
			tpl, err := template.New(key).Funcs(s.funcs(d)).Parse(t)
			if err != nil {
				return "", fmt.Errorf("Text %q: %w", key, err)
			}
			var b strings.Builder
			err = tpl.Execute(&b, d)
			return b.String(), err
		},
		// ` lang="de"`, wenn für key der Text der Standardsprache einspringt:
		// für das umschließende Element, damit Vorlesefunktionen und
		// Übersetzer die Sprache kennen. Sonst leer.
		"langOf": func(key string) (string, error) {
			_, fb, err := s.Text(d.Lang.Code, key)
			if fb {
				return fmt.Sprintf(` lang="%s"`, s.lang(s.Config.Default).BCP47), err
			}
			return "", err
		},
		// Pfad dieser Website in der Sprache der Seite: url "/impressum.html".
		"url": func(p string) string { return d.Lang.URL(p) },
		// Absolute Adresse: abs "/" → https://…/en/.
		"abs": func(p string) string { return s.Config.BaseURL + d.Lang.URL(p) },
		// Wert als JSON-Literal (für JSON-LD, Manifest, Skripte). <, > und &
		// werden als \u003c usw. geschrieben, damit ein Text das umgebende
		// <script> nicht beenden kann.
		"json": func(v any) (string, error) {
			b, err := json.Marshal(v)
			return string(b), err
		},
		// Text als Attributwert: wie t, aber mit &, <, > und " maskiert.
		// Für Texte ohne HTML (Beschreibungen, aria-label, title).
		"attr": func(key string) (string, error) {
			t, _, err := s.Text(d.Lang.Code, key)
			return attrEscaper.Replace(t), err
		},
		// Inhalt von <meta name="robots">: in einer Entwurfssprache und auf
		// einer Seite ohne eigene Übersetzung (Page.Main) immer
		// "noindex, follow", sonst der angegebene Wert.
		"robots": func(v string) string {
			if !d.Lang.Published || !s.Translated(d.Page, d.Lang.Code) {
				return "noindex, follow"
			}
			return v
		},
		// <link rel="alternate" hreflang> für alle freigeschalteten Sprachen,
		// in denen es die Seite übersetzt gibt, und x-default (Standardsprache).
		// In einer Entwurfssprache und auf einer nicht übersetzten Seite nichts.
		"hreflang": func() string {
			if !d.Lang.Published || !s.Translated(d.Page, d.Lang.Code) {
				return ""
			}
			var lines []string
			for _, a := range d.Alternates {
				if a.Lang.Published && s.Translated(d.Page, a.Lang.Code) {
					lines = append(lines, fmt.Sprintf(`<link rel="alternate" hreflang="%s" href="%s%s">`, a.Lang.Code, s.Config.BaseURL, a.URL))
				}
			}
			lines = append(lines, fmt.Sprintf(`<link rel="alternate" hreflang="x-default" href="%s%s">`, s.Config.BaseURL, d.Default.URL(d.Page.URLPath())))
			return strings.Join(lines, "\n") + "\n"
		},
	}
}

// Build writes every page in every language, the JavaScript texts and
// sitemap-seiten.xml into out.
func (s *Site) Build(out string) error {
	def := *s.lang(s.Config.Default)
	for _, p := range s.Config.Pages {
		src := filepath.Join(s.Dir, "pages", p.File)
		body, err := os.ReadFile(src)
		if err != nil {
			return err
		}
		for _, l := range s.Config.Languages {
			if !p.In(l.Code) {
				continue
			}
			d := &Data{Lang: l, Default: def, Languages: s.Config.Languages, Page: p, Pages: s.Config.Pages,
				Path: l.URL(p.URLPath()), Alternates: s.alternates(p, l), BaseURL: s.Config.BaseURL}
			d.Canonical = d.Path
			if !s.Translated(p, l.Code) {
				d.Canonical = def.URL(p.URLPath())
			}
			tpl := template.New(p.File).Funcs(s.funcs(d)).Option("missingkey=error")
			if len(s.partials) > 0 && strings.HasSuffix(p.File, ".html") {
				if tpl, err = tpl.ParseFiles(s.partials...); err != nil {
					return err
				}
			}
			if _, err := tpl.New(p.File).Parse(string(body)); err != nil {
				return err
			}
			var b bytes.Buffer
			if err := tpl.ExecuteTemplate(&b, p.File, d); err != nil {
				return fmt.Errorf("%s (%s): %w", p.File, l.Code, err)
			}
			dst := filepath.Join(out, filepath.FromSlash(strings.TrimPrefix(l.URL("/"+p.File), "/")))
			if err := write(dst, b.Bytes()); err != nil {
				return err
			}
		}
	}
	for _, l := range s.Config.Languages {
		if err := s.writeScript(out, l); err != nil {
			return err
		}
	}
	return s.writeSitemap(filepath.Join(out, "sitemap-seiten.xml"))
}

// attrEscaper masks a text for a double-quoted attribute value; unlike
// html.EscapeString it leaves ' alone (no change to existing pages).
var attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;")

// writeScript writes assets/i18n/<code>.js: the js.* texts (with the default
// language for missing ones) and the helpers I18N.t and I18N.url.
func (s *Site) writeScript(out string, l Language) error {
	msgs := map[string]string{}
	for k := range s.Messages[s.Config.Default] {
		if name, ok := strings.CutPrefix(k, "js."); ok {
			t, _, _ := s.Text(l.Code, k)
			msgs[name] = t
		}
	}
	m, err := json.MarshalIndent(msgs, "  ", "  ")
	if err != nil {
		return err
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, `// Erzeugt von tools/gensite aus site/i18n/%s.json (Schlüssel js.*) – nicht von Hand ändern.
// I18N.t("schluessel", { name: "…" }) liefert den Text mit eingesetzten {name};
// I18N.url("/fehler-melden.html") den Pfad in dieser Sprache.
"use strict";
self.I18N = {
  lang: %q,
  prefix: %q,
  messages: %s,
  t(key, vars) {
    const s = Object.prototype.hasOwnProperty.call(this.messages, key) ? this.messages[key] : key;
    return vars ? s.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? String(vars[k]) : m)) : s;
  },
  url(path) { return this.prefix + path; },
};
`, l.Code, l.Code, l.Prefix, m)
	return write(filepath.Join(out, "assets", "i18n", l.Code+".js"), b.Bytes())
}

func (s *Site) writeSitemap(dst string) error {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
`)
	def := *s.lang(s.Config.Default)
	for _, p := range s.Config.Pages {
		if !p.Sitemap {
			continue
		}
		for _, l := range s.Config.Languages {
			if !l.Published || !s.Translated(p, l.Code) {
				continue
			}
			// __DATE:file__: build.sh puts in the date of the last change of
			// the template (and texts) or of the static file
			fmt.Fprintf(&b, "  <url>\n    <loc>%s%s</loc>\n    <lastmod>__DATE:%s__</lastmod>\n", s.Config.BaseURL, l.URL(p.URLPath()), p.File)
			if len(p.Languages) != 1 {
				for _, a := range s.Config.Languages {
					if a.Published && s.Translated(p, a.Code) {
						fmt.Fprintf(&b, "    <xhtml:link rel=\"alternate\" hreflang=\"%s\" href=\"%s%s\"/>\n", a.Code, s.Config.BaseURL, a.URL(p.URLPath()))
					}
				}
				fmt.Fprintf(&b, "    <xhtml:link rel=\"alternate\" hreflang=\"x-default\" href=\"%s%s\"/>\n", s.Config.BaseURL, def.URL(p.URLPath()))
			}
			b.WriteString("  </url>\n")
		}
	}
	for _, u := range s.Config.SitemapExtra {
		fmt.Fprintf(&b, "  <url><loc>%s%s</loc><lastmod>__DATE:%s__</lastmod></url>\n", s.Config.BaseURL, u, strings.TrimPrefix(u, "/"))
	}
	b.WriteString("</urlset>\n")
	return write(dst, []byte(b.String()))
}

// WriteSitemapIndex writes sitemap.xml listing every sitemap-*.xml in out
// (gensite's sitemap-seiten.xml, those from static/ and other generators).
// build.sh runs it (-sitemap-index) after all sitemaps are written.
func (s *Site) WriteSitemapIndex(out string) error {
	files, err := filepath.Glob(filepath.Join(out, "sitemap-*.xml"))
	if err != nil {
		return err
	}
	sort.Strings(files)
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>
<sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
`)
	for _, f := range files {
		fmt.Fprintf(&b, "  <sitemap><loc>%s/%s</loc><lastmod>__DATE__</lastmod></sitemap>\n", s.Config.BaseURL, filepath.Base(f))
	}
	b.WriteString("</sitemapindex>\n")
	return write(filepath.Join(out, "sitemap.xml"), []byte(b.String()))
}

func write(name string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return err
	}
	if _, err := os.Stat(name); err == nil {
		return fmt.Errorf("%s gibt es schon (static/ und pages/ überschneiden sich?)", name)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.WriteFile(name, b, 0o644)
}
