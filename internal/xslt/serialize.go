package xslt

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

func readFile(s *Stylesheet, p string) ([]byte, error) { return fs.ReadFile(s.fsys, p) }

// Indent reports whether xsl:output asks for indentation.
func (s *Stylesheet) Indent() bool { return s.indent }

// Serialize writes a document or element as XML with namespace fixup: every
// element and attribute name gets a declaration in scope, declarations the
// tree carries (namespace nodes) are kept.
func Serialize(n *xmltree.Node, indent, decl bool) []byte {
	var b strings.Builder
	if decl {
		b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
		if indent {
			b.WriteByte('\n')
		}
	}
	w := &writer{b: &b, indent: indent}
	scope := map[string]string{"": "", "xml": "http://www.w3.org/XML/1998/namespace"}
	if n.Kind == xmltree.DocumentNode {
		for _, c := range n.Children {
			w.node(c, scope, 0)
			if indent {
				b.WriteByte('\n')
			}
		}
	} else {
		w.node(n, scope, 0)
	}
	return []byte(b.String())
}

type writer struct {
	b      *strings.Builder
	indent bool
	gen    int
}

func (w *writer) node(n *xmltree.Node, scope map[string]string, depth int) {
	switch n.Kind {
	case xmltree.TextNode:
		w.b.WriteString(escape(n.Value, false))
	case xmltree.CommentNode:
		w.b.WriteString("<!--" + n.Value + "-->")
	case xmltree.PINode:
		w.b.WriteString("<?" + n.Local + " " + n.Value + "?>")
	case xmltree.ElementNode:
		w.element(n, scope, depth)
	}
}

func (w *writer) element(n *xmltree.Node, outer map[string]string, depth int) {
	scope := outer
	copied := false
	decls := map[string]string{}
	bind := func(prefix, uri string) {
		if cur, ok := scope[prefix]; ok && cur == uri {
			return
		}
		if !copied {
			copied = true
			scope = make(map[string]string, len(outer)+2)
			for k, v := range outer {
				scope[k] = v
			}
		}
		scope[prefix] = uri
		decls[prefix] = uri
	}
	// namespace nodes of the element first (so that their prefixes are reused)
	for p, u := range n.NS {
		if p == "xml" {
			continue
		}
		if p == "" && n.Space == "" && u != "" {
			continue // would put the element into a namespace
		}
		bind(p, u)
	}
	prefix := n.Prefix
	if cur, ok := scope[prefix]; !ok || cur != n.Space {
		if n.Space == "" && prefix != "" {
			prefix = ""
		}
		bind(prefix, n.Space)
	}
	name := n.Local
	if prefix != "" {
		name = prefix + ":" + n.Local
	}
	type attrOut struct{ name, value string }
	var attrs []attrOut
	for _, a := range n.Attrs {
		an := a.Local
		if a.Space != "" {
			p := a.Prefix
			if p == "" || scope[p] != a.Space {
				p = ""
				for k, u := range scope {
					if k != "" && u == a.Space {
						p = k
						break
					}
				}
				if p == "" {
					w.gen++
					p = fmt.Sprintf("ns%d", w.gen)
				}
				bind(p, a.Space)
			}
			an = p + ":" + a.Local
		}
		attrs = append(attrs, attrOut{an, a.Value})
	}

	w.b.WriteString("<" + name)
	keys := make([]string, 0, len(decls))
	for p := range decls {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	for _, p := range keys {
		if p == "" {
			fmt.Fprintf(w.b, ` xmlns="%s"`, escape(decls[p], true))
		} else {
			fmt.Fprintf(w.b, ` xmlns:%s="%s"`, p, escape(decls[p], true))
		}
	}
	for _, a := range attrs {
		fmt.Fprintf(w.b, ` %s="%s"`, a.name, escape(a.value, true))
	}
	if len(n.Children) == 0 {
		w.b.WriteString("/>")
		return
	}
	w.b.WriteString(">")
	pretty := w.indent && elementOnly(n)
	for _, c := range n.Children {
		if pretty {
			w.b.WriteString("\n" + strings.Repeat("   ", depth+1))
		}
		w.node(c, scope, depth+1)
	}
	if pretty {
		w.b.WriteString("\n" + strings.Repeat("   ", depth))
	}
	w.b.WriteString("</" + name + ">")
}

// elementOnly: no text other than whitespace (safe to indent).
func elementOnly(n *xmltree.Node) bool {
	for _, c := range n.Children {
		if c.Kind == xmltree.TextNode && strings.TrimSpace(c.Value) != "" {
			return false
		}
	}
	return true
}

func escape(s string, attr bool) string {
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '&':
			b.WriteString("&amp;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		case '"':
			if attr {
				b.WriteString("&quot;")
			} else {
				b.WriteRune(r)
			}
		case '\n', '\t', '\r':
			if attr {
				fmt.Fprintf(&b, "&#x%X;", r)
			} else if r == '\r' {
				b.WriteString("&#xD;")
			} else {
				b.WriteRune(r)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
