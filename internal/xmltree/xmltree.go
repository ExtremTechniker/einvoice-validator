// Package xmltree is a small XDM-like XML tree: element and attribute names
// keep their lexical prefix (XPath name() needs it), nodes know their line
// and column and their position in document order.
package xmltree

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync/atomic"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/ianaindex"
)

// Kind is the XDM node kind.
type Kind uint8

const (
	DocumentNode Kind = iota
	ElementNode
	AttributeNode
	TextNode
	CommentNode
	PINode
)

const nsXML = "http://www.w3.org/XML/1998/namespace"

// Node is a node of a parsed document.
type Node struct {
	Kind   Kind
	Space  string // namespace URI (elements, attributes)
	Local  string // local name (elements, attributes), target (PIs)
	Prefix string // lexical prefix as written in the document
	Value  string // text, comment, PI and attribute content

	Parent   *Node
	Children []*Node
	Attrs    []*Node
	// NS holds the namespace declarations made on this element (prefix -> URI,
	// "" = default namespace).
	NS map[string]string

	Line, Col int
	// EndLine/EndCol: position after the end tag (elements) or after the
	// last character (text); validators report value errors there, as Xerces.
	EndLine, EndCol int
	Doc             *Document

	order int
}

// Document is a parsed XML document.
type Document struct {
	Root *Node // the document node
	URI  string
	id   int64
}

var docIDs atomic.Int64

var utf16DeclRE = regexp.MustCompile(`(?i)^(<\?xml[^>]*encoding=["'])utf-16(?:le|be)?(["'])`)

// Name returns the lexical QName (prefix:local).
func (n *Node) Name() string {
	if n.Prefix == "" {
		return n.Local
	}
	return n.Prefix + ":" + n.Local
}

// Element returns the document element of a document node.
func (d *Document) Element() *Node {
	for _, c := range d.Root.Children {
		if c.Kind == ElementNode {
			return c
		}
	}
	return nil
}

// StringValue returns the XDM string value.
func (n *Node) StringValue() string {
	switch n.Kind {
	case ElementNode, DocumentNode:
		if len(n.Children) == 1 && n.Children[0].Kind == TextNode {
			return n.Children[0].Value
		}
		var b strings.Builder
		n.appendText(&b)
		return b.String()
	default:
		return n.Value
	}
}

func (n *Node) appendText(b *strings.Builder) {
	for _, c := range n.Children {
		switch c.Kind {
		case TextNode:
			b.WriteString(c.Value)
		case ElementNode:
			c.appendText(b)
		}
	}
}

// Before reports whether a precedes b in document order (documents are
// ordered by creation).
func Before(a, b *Node) bool {
	if a.Doc != b.Doc {
		return a.Doc.id < b.Doc.id
	}
	return a.order < b.order
}

// Order is the node's position in document order within its document.
func (n *Node) Order() int { return n.order }

// LookupNS resolves a prefix with the namespace declarations in scope at n.
func (n *Node) LookupNS(prefix string) (string, bool) {
	if prefix == "xml" {
		return nsXML, true
	}
	for e := n; e != nil; e = e.Parent {
		if uri, ok := e.NS[prefix]; ok {
			return uri, true
		}
	}
	if prefix == "" {
		return "", true
	}
	return "", false
}

// InScopeNS returns all namespace bindings in scope at n.
func (n *Node) InScopeNS() map[string]string {
	m := map[string]string{"xml": nsXML}
	var chain []*Node
	for e := n; e != nil; e = e.Parent {
		chain = append(chain, e)
	}
	for i := len(chain) - 1; i >= 0; i-- {
		for p, u := range chain[i].NS {
			m[p] = u
		}
	}
	return m
}

// ChildElements returns the element children.
func (n *Node) ChildElements() []*Node {
	var out []*Node
	for _, c := range n.Children {
		if c.Kind == ElementNode {
			out = append(out, c)
		}
	}
	return out
}

// Attr returns the value of the no-namespace attribute local.
func (n *Node) Attr(local string) (string, bool) {
	for _, a := range n.Attrs {
		if a.Space == "" && a.Local == local {
			return a.Value, true
		}
	}
	return "", false
}

// SyntaxError is a well-formedness error.
type SyntaxError struct {
	Line, Col int
	Msg       string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("line %d, column %d: %s", e.Line, e.Col, e.Msg)
}

// Parse parses a document. DOCTYPE declarations are refused (no DTDs, no
// external entities), like the KoSIT validator's hardened parser.
func Parse(data []byte, uri string) (*Document, error) { return parse(data, uri, false) }

// ParseTrusted parses a trusted local file (a schema of the configuration):
// a DOCTYPE declaration is skipped instead of refused. Its declarations are
// not applied (no default attributes, no entities), so documents that
// depend on them still fail.
func ParseTrusted(data []byte, uri string) (*Document, error) { return parse(data, uri, true) }

func parse(data []byte, uri string, allowDoctype bool) (*Document, error) {
	data, err := decodeBOM(data)
	if err != nil {
		return nil, &SyntaxError{Line: 1, Col: 1, Msg: err.Error()}
	}
	doc := &Document{URI: uri, id: docIDs.Add(1)}
	doc.Root = &Node{Kind: DocumentNode, Doc: doc, Line: 1, Col: 1}

	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	// encoding/xml counts columns in bytes; Xerces (and KoSIT) in characters
	lineStarts := []int{0, 0}
	for i, b := range data {
		if b == '\n' {
			lineStarts = append(lineStarts, i+1)
		}
	}
	// Positions are asked for in document order, so the rune count of the
	// current line is carried forward instead of recounted from the line
	// start each time (that was quadratic for single-line documents).
	cacheLine, cacheByte, cacheRunes := -1, 0, 0
	runeCol := func(line, col int) int {
		if line < 1 || line >= len(lineStarts) || col < 1 {
			return col
		}
		start := lineStarts[line]
		stop := min(start+col-1, len(data))
		if stop < start {
			return col
		}
		if line != cacheLine || stop < cacheByte {
			cacheLine, cacheByte, cacheRunes = line, start, 0
		}
		cacheRunes += utf8.RuneCount(data[cacheByte:stop])
		cacheByte = stop
		return cacheRunes + 1
	}
	pos := func() (int, int) {
		l, c := dec.InputPos()
		return l, runeCol(l, c)
	}
	dec.CharsetReader = func(label string, input io.Reader) (io.Reader, error) {
		enc, err := ianaindex.IANA.Encoding(label)
		if err != nil || enc == nil {
			return nil, fmt.Errorf("unsupported encoding %q", label)
		}
		return enc.NewDecoder().Reader(input), nil
	}

	fail := func(msg string, args ...any) error {
		line, col := dec.InputPos()
		return &SyntaxError{Line: line, Col: col, Msg: fmt.Sprintf(msg, args...)}
	}

	cur := doc.Root
	order := 0
	var text strings.Builder
	textLine, textCol := 0, 0
	textEndLine, textEndCol := 0, 0
	sawRoot := false

	flushText := func() {
		if text.Len() == 0 {
			return
		}
		if cur.Kind == ElementNode {
			order++
			cur.Children = append(cur.Children, &Node{Kind: TextNode, Value: text.String(), Parent: cur, Doc: doc, Line: textLine, Col: textCol, EndLine: textEndLine, EndCol: textEndCol, order: order})
		}
		text.Reset()
	}

	for {
		line, col := pos()
		tok, err := dec.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			var se *xml.SyntaxError
			if errors.As(err, &se) {
				_, c := pos()
				msg := se.Msg
				if !sawRoot {
					msg = "Content is not allowed in prolog." // Xerces' wording for junk before the root element
				}
				return nil, &SyntaxError{Line: se.Line, Col: c, Msg: msg}
			}
			return nil, fail("%v", err)
		}

		switch t := tok.(type) {
		case xml.StartElement:
			flushText()
			if cur == doc.Root && sawRoot {
				return nil, fail("The markup in the document following the root element must be well-formed.")
			}
			sawRoot = true
			order++
			el := &Node{Kind: ElementNode, Local: t.Name.Local, Prefix: t.Name.Space, Parent: cur, Doc: doc, order: order}
			el.Line, el.Col = pos()
			for _, a := range t.Attr {
				switch {
				case a.Name.Space == "xmlns":
					if el.NS == nil {
						el.NS = map[string]string{}
					}
					el.NS[a.Name.Local] = a.Value
				case a.Name.Space == "" && a.Name.Local == "xmlns":
					if el.NS == nil {
						el.NS = map[string]string{}
					}
					el.NS[""] = a.Value
				}
			}
			uri, ok := el.LookupNS(el.Prefix)
			if !ok {
				return nil, fail("The prefix %q for element %q is not bound.", el.Prefix, el.Name())
			}
			el.Space = uri
			seen := map[[2]string]bool{}
			for _, a := range t.Attr {
				if a.Name.Space == "xmlns" || (a.Name.Space == "" && a.Name.Local == "xmlns") {
					continue
				}
				at := &Node{Kind: AttributeNode, Local: a.Name.Local, Prefix: a.Name.Space, Value: a.Value, Parent: el, Doc: doc, Line: el.Line, Col: el.Col}
				if at.Prefix != "" {
					u, ok := el.LookupNS(at.Prefix)
					if !ok {
						return nil, fail("The prefix %q for attribute %q associated with an element type %q is not bound.", at.Prefix, at.Name(), el.Name())
					}
					at.Space = u
				}
				key := [2]string{at.Space, at.Local}
				if seen[key] {
					return nil, fail("Attribute %q was already specified for element %q.", at.Name(), el.Name())
				}
				seen[key] = true
				order++
				at.order = order
				el.Attrs = append(el.Attrs, at)
			}
			cur.Children = append(cur.Children, el)
			cur = el

		case xml.EndElement:
			flushText()
			if cur.Kind != ElementNode {
				return nil, fail("unexpected end element </%s>", t.Name.Local)
			}
			if t.Name.Local != cur.Local || t.Name.Space != cur.Prefix {
				return nil, fail("The element type %q must be terminated by the matching end-tag \"</%s>\".", cur.Name(), cur.Name())
			}
			cur.EndLine, cur.EndCol = pos()
			cur = cur.Parent

		case xml.CharData:
			if cur.Kind != ElementNode {
				if len(bytes.TrimSpace(t)) > 0 {
					return nil, fail("Content is not allowed in prolog or trailing section.")
				}
				continue
			}
			if text.Len() == 0 {
				textLine, textCol = line, col
			}
			text.Write(t)
			textEndLine, textEndCol = pos()

		case xml.Comment:
			flushText()
			order++
			cur.Children = append(cur.Children, &Node{Kind: CommentNode, Value: string(t), Parent: cur, Doc: doc, Line: line, Col: col, order: order})

		case xml.ProcInst:
			if t.Target == "xml" {
				continue
			}
			flushText()
			order++
			cur.Children = append(cur.Children, &Node{Kind: PINode, Local: t.Target, Value: string(t.Inst), Parent: cur, Doc: doc, Line: line, Col: col, order: order})

		case xml.Directive:
			if !allowDoctype || !bytes.HasPrefix(bytes.TrimSpace(t), []byte("DOCTYPE")) {
				return nil, fail("DOCTYPE is disallowed.")
			}
		}
	}

	if cur != doc.Root {
		return nil, fail("XML document structures must start and end within the same entity.")
	}
	if !sawRoot {
		return nil, &SyntaxError{Line: 1, Col: 1, Msg: "Premature end of file."}
	}
	return doc, nil
}

// DecodeBOM returns data as UTF-8 without byte order mark: a UTF-8 BOM is
// removed, UTF-16 (detected by its BOM) is converted. Other input is
// returned unchanged.
func DecodeBOM(data []byte) ([]byte, error) { return decodeBOM(data) }

// HasUTF16BOM reports whether data starts with a UTF-16 byte order mark.
func HasUTF16BOM(data []byte) bool {
	return bytes.HasPrefix(data, []byte{0xFF, 0xFE}) || bytes.HasPrefix(data, []byte{0xFE, 0xFF})
}

// decodeBOM removes a UTF-8 byte order mark and converts UTF-16 (detected by
// its BOM) to UTF-8; encoding/xml handles neither.
func decodeBOM(data []byte) ([]byte, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		return data[3:], nil
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}), bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		le := data[0] == 0xFF
		body := data[2:]
		if len(body)%2 != 0 {
			return nil, errors.New("Invalid UTF-16 document: odd number of bytes.")
		}
		u := make([]uint16, len(body)/2)
		for i := range u {
			if le {
				u[i] = uint16(body[2*i]) | uint16(body[2*i+1])<<8
			} else {
				u[i] = uint16(body[2*i])<<8 | uint16(body[2*i+1])
			}
		}
		out := []byte(string(utf16.Decode(u)))
		// the declaration still says UTF-16; the decoder must not re-decode
		return utf16DeclRE.ReplaceAll(out, []byte("${1}UTF-8${2}")), nil
	}
	return data, nil
}

// NewDocument returns an empty document (only the document node) for trees
// built in memory. Call Renumber once the tree is complete.
func NewDocument(uri string) *Document {
	doc := &Document{URI: uri, id: docIDs.Add(1)}
	doc.Root = &Node{Kind: DocumentNode, Doc: doc}
	return doc
}

// Renumber sets Doc, Parent links and document order for every node below
// d.Root, after the tree was built or changed in memory.
func (d *Document) Renumber() {
	order := 0
	d.Root.Doc = d
	d.Root.Parent = nil
	d.Root.number(d, &order)
}

// NewFragment makes the parentless node n (and its subtree) a tree of its
// own: a fresh document identity and document order, but n stays the root
// of the tree (XSLT temporary nodes without a document node).
func NewFragment(n *Node) {
	doc := &Document{id: docIDs.Add(1)}
	doc.Root = &Node{Kind: DocumentNode, Doc: doc} // not connected to n
	order := 0
	n.Parent = nil
	n.number(doc, &order)
}

func (n *Node) number(doc *Document, order *int) {
	n.Doc = doc
	n.order = *order
	*order++
	for _, a := range n.Attrs {
		a.Parent, a.Doc, a.order = n, doc, *order
		*order++
	}
	for _, c := range n.Children {
		c.Parent = n
		c.number(doc, order)
	}
}

// Root returns the root of the tree containing n (a document node, or a
// parentless node of a fragment).
func (n *Node) Root() *Node {
	for n.Parent != nil {
		n = n.Parent
	}
	return n
}
