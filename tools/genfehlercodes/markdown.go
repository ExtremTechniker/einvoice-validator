package main

import (
	"bufio"
	"fmt"
	"html"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

// The explanations are written in a small Markdown subset:
//
//	paragraphs, "- " and "1. " lists, "### " headings, ``` code blocks,
//	`code`, **bold**, [text](url)
//
// Rule codes in the text (BR-DE-15, …) become links to their pages.

// loadContent reads the hand-written explanations: Markdown files with one
// section per rule:
//
//	# BR-DE-15
//	Title line
//
//	Explanation …
//	---
//	How to fix it …
func loadContent(fsys fs.FS) (map[string]content, error) {
	out := map[string]content{}
	files, err := fs.Glob(fsys, "*.md")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		data, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		var code string
		var lines []string
		flush := func() error {
			if code == "" {
				return nil
			}
			if _, dup := out[code]; dup {
				return fmt.Errorf("%s: %s twice", f, code)
			}
			c, err := parseSection(lines)
			if err != nil {
				return fmt.Errorf("%s: %s: %w", f, code, err)
			}
			out[code] = c
			return nil
		}
		sc := bufio.NewScanner(strings.NewReader(string(data)))
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "# ") {
				if err := flush(); err != nil {
					return nil, err
				}
				code, lines = strings.TrimSpace(line[2:]), nil
				continue
			}
			lines = append(lines, line)
		}
		if err := flush(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func parseSection(lines []string) (content, error) {
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	if len(lines) == 0 {
		return content{}, fmt.Errorf("empty")
	}
	c := content{Title: strings.TrimSpace(lines[0])}
	rest := strings.Join(lines[1:], "\n")
	explain, fix, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return content{}, fmt.Errorf("no --- between explanation and fix")
	}
	c.Explain, c.Fix = strings.TrimSpace(explain), strings.TrimSpace(fix)
	if c.Explain == "" || c.Fix == "" {
		return content{}, fmt.Errorf("explanation or fix empty")
	}
	return c, nil
}

// renderer turns Markdown into HTML; link decides which codes get a link.
type renderer struct {
	self string
	link func(code string) bool
}

func (r renderer) render(md string) string {
	var b strings.Builder
	lines := strings.Split(md, "\n")
	for i := 0; i < len(lines); {
		line := lines[i]
		trim := strings.TrimSpace(line)
		switch {
		case trim == "":
			i++
		case strings.HasPrefix(trim, "```"):
			lang := strings.TrimPrefix(trim, "```")
			i++
			var code []string
			for i < len(lines) && strings.TrimSpace(lines[i]) != "```" {
				code = append(code, lines[i])
				i++
			}
			i++
			label := ""
			if lang != "" {
				label = fmt.Sprintf(` data-lang="%s"`, html.EscapeString(lang))
			}
			fmt.Fprintf(&b, "<pre class=\"code\"%s><code>%s</code></pre>\n", label, html.EscapeString(strings.Join(code, "\n")))
		case strings.HasPrefix(trim, "### "):
			fmt.Fprintf(&b, "<h3>%s</h3>\n", r.inline(trim[4:]))
			i++
		case strings.HasPrefix(trim, "- "), olRe.MatchString(trim):
			tag := "ul"
			itemRe := ulRe
			if olRe.MatchString(trim) {
				tag, itemRe = "ol", olRe
			}
			fmt.Fprintf(&b, "<%s>\n", tag)
			for i < len(lines) && itemRe.MatchString(strings.TrimSpace(lines[i])) {
				item := itemRe.ReplaceAllString(strings.TrimSpace(lines[i]), "")
				i++
				// continuation lines (indented)
				for i < len(lines) && strings.HasPrefix(lines[i], "  ") && strings.TrimSpace(lines[i]) != "" {
					item += " " + strings.TrimSpace(lines[i])
					i++
				}
				fmt.Fprintf(&b, "<li>%s</li>\n", r.inline(item))
			}
			fmt.Fprintf(&b, "</%s>\n", tag)
		default:
			var para []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if t == "" || strings.HasPrefix(t, "```") || strings.HasPrefix(t, "### ") || strings.HasPrefix(t, "- ") || olRe.MatchString(t) {
					break
				}
				para = append(para, t)
				i++
			}
			fmt.Fprintf(&b, "<p>%s</p>\n", r.inline(strings.Join(para, " ")))
		}
	}
	return b.String()
}

var (
	ulRe      = regexp.MustCompile(`^- `)
	olRe      = regexp.MustCompile(`^\d+\. `)
	boldRe    = regexp.MustCompile(`\*\*(.+?)\*\*`)
	linkRe    = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
	codeRefRe = regexp.MustCompile(`\b(?:BR|UBL|CII|PEPPOL)-[A-Z0-9]+(?:-[A-Za-z0-9]+)*\b`)
)

// inline renders `code`, **bold**, [links](url) and links rule codes.
func (r renderer) inline(s string) string {
	var b strings.Builder
	parts := strings.Split(s, "`")
	for i, p := range parts {
		if i%2 == 1 {
			b.WriteString("<code>" + html.EscapeString(p) + "</code>")
			continue
		}
		// links first, so their text is not linked again
		last := 0
		for _, m := range linkRe.FindAllStringSubmatchIndex(p, -1) {
			b.WriteString(r.text(p[last:m[0]]))
			text, href := p[m[2]:m[3]], p[m[4]:m[5]]
			rel := ""
			if strings.HasPrefix(href, "http") {
				rel = ` rel="noopener"`
			}
			fmt.Fprintf(&b, `<a href="%s"%s>%s</a>`, html.EscapeString(href), rel, html.EscapeString(text))
			last = m[1]
		}
		b.WriteString(r.text(p[last:]))
	}
	return b.String()
}

func (r renderer) text(s string) string {
	s = strings.ReplaceAll(html.EscapeString(s), "&amp;nbsp;", "&nbsp;")
	s = boldRe.ReplaceAllString(s, "<strong>$1</strong>")
	return codeRefRe.ReplaceAllStringFunc(s, func(code string) string {
		if code == r.self || r.link == nil || !r.link(code) {
			return code
		}
		return fmt.Sprintf(`<a href="%s">%s</a>`, pageURL(code), code)
	})
}

func pageURL(code string) string { return path.Join("/fehlercodes", code+".html") }
