// Package schematron runs ISO Schematron rules that were compiled to XSLT by
// the ISO skeleton (iso_svrl_for_xslt2), without an XSLT processor: the
// stylesheet is read as a rule program and the XPath expressions are
// evaluated with package xpath. This keeps the rule IDs, flags and messages of
// the compiled stylesheets the KoSIT validator executes.
//
// Only the constructs the skeleton generates are accepted; anything else makes
// Load fail instead of being silently ignored.
package schematron

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
	"github.com/ExtremTechniker/einvoice-validator/internal/xpath"
)

const (
	nsXSL  = "http://www.w3.org/1999/XSL/Transform"
	nsSVRL = "http://purl.oclc.org/dsdl/svrl"
)

// Finding is a failed assert or a successful report.
type Finding struct {
	ID       string
	Flag     string
	Role     string
	Location string
	Text     string
	Test     string
	Context  string // rule context pattern
	Report   bool   // successful-report (true) or failed-assert (false)
	Node     *xmltree.Node
}

// Schema is a loaded rule set. It is safe for concurrent use.
type Schema struct {
	Title    string
	patterns []*pattern
	globals  []*global
	location locationStyle

	fsys   fs.FS
	dir    string
	docsMu sync.Mutex
	docs   map[string]*xmltree.Document
}

type locationStyle int

const (
	locFullPath locationStyle = iota // /*:a[namespace-uri()='…'][1]
	locFullPath2
	locFullPath3 // /rsm:a/ram:b[1]
)

type pattern struct {
	mode  string
	rules []*rule
}

type rule struct {
	context  string
	match    *xpath.Expr
	priority float64
	body     []instr
}

type instr struct {
	// let
	letName string
	letExpr *xpath.Expr
	letText []textPart

	// assert / report
	test   *xpath.Expr
	report bool
	id     string
	flag   string
	role   string
	text   []textPart
}

type textPart struct {
	lit  string
	expr *xpath.Expr
}

type global struct {
	name string
	expr *xpath.Expr // nil: value is text
	text []textPart
}

// Load reads a compiled Schematron stylesheet (and the stylesheets it imports).
func Load(fsys fs.FS, file string) (*Schema, error) {
	s := &Schema{fsys: fsys, docs: map[string]*xmltree.Document{}}
	if err := s.loadModule(file, true); err != nil {
		return nil, fmt.Errorf("schematron %s: %w", file, err)
	}
	if len(s.patterns) == 0 {
		return nil, fmt.Errorf("schematron %s: no patterns found", file)
	}
	return s, nil
}

func readXML(fsys fs.FS, file string) (*xmltree.Document, error) {
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, err
	}
	return xmltree.Parse(data, file)
}

// loadModule loads one stylesheet module. Imported modules have lower
// precedence, so the importing module only contributes overrides of the
// location mode (as the KoSIT/ZUGFeRD wrapper stylesheets do).
func (s *Schema) loadModule(file string, top bool) error {
	doc, err := readXML(s.fsys, file)
	if err != nil {
		return err
	}
	root := doc.Element()
	if root == nil || root.Space != nsXSL || (root.Local != "stylesheet" && root.Local != "transform") {
		return fmt.Errorf("%s is not an XSLT stylesheet", file)
	}

	var imports []string
	for _, el := range root.ChildElements() {
		if el.Space == nsXSL && el.Local == "import" {
			href, _ := el.Attr("href")
			imports = append(imports, path.Join(path.Dir(file), href))
		}
	}

	if len(imports) > 0 {
		if len(imports) != 1 {
			return fmt.Errorf("%s: only a single xsl:import is supported", file)
		}
		if err := s.loadModule(imports[0], false); err != nil {
			return err
		}
		// The wrapper may only override the location mode.
		for _, el := range root.ChildElements() {
			if el.Space != nsXSL {
				return fmt.Errorf("%s: unexpected element %s", file, el.Name())
			}
			switch el.Local {
			case "import":
			case "template":
				mode, _ := el.Attr("mode")
				if mode != "schematron-select-full-path" {
					return fmt.Errorf("%s: unsupported template override (mode %q)", file, mode)
				}
				if err := s.setLocationStyle(el); err != nil {
					return fmt.Errorf("%s: %w", file, err)
				}
			default:
				return fmt.Errorf("%s: unsupported top-level element xsl:%s", file, el.Local)
			}
		}
		return nil
	}

	s.dir = path.Dir(file)
	return s.loadSkeleton(file, root)
}

func (s *Schema) setLocationStyle(tpl *xmltree.Node) error {
	for _, c := range tpl.ChildElements() {
		if c.Space == nsXSL && c.Local == "apply-templates" {
			mode, _ := c.Attr("mode")
			switch mode {
			case "schematron-get-full-path":
				s.location = locFullPath
			case "schematron-get-full-path-2":
				s.location = locFullPath2
			case "schematron-get-full-path-3":
				s.location = locFullPath3
			default:
				return fmt.Errorf("unsupported location mode %q", mode)
			}
			return nil
		}
	}
	return fmt.Errorf("location template without apply-templates")
}

func staticContext(el *xmltree.Node) *xpath.StaticContext {
	return &xpath.StaticContext{Namespaces: el.InScopeNS()}
}

func compile(el *xmltree.Node, attr string) (*xpath.Expr, error) {
	src, ok := el.Attr(attr)
	if !ok {
		return nil, fmt.Errorf("line %d: <%s> without @%s", el.Line, el.Name(), attr)
	}
	e, err := xpath.Compile(src, staticContext(el))
	if err != nil {
		return nil, fmt.Errorf("line %d: %w", el.Line, err)
	}
	return e, nil
}

// infrastructure modes the skeleton always generates
var skeletonModes = map[string]bool{
	"schematron-select-full-path": true, "schematron-get-full-path": true,
	"schematron-get-full-path-2": true, "schematron-get-full-path-3": true,
	"generate-id-from-path": true, "generate-id-2": true,
}

func (s *Schema) loadSkeleton(file string, root *xmltree.Node) error {
	type modeTemplates struct{ rules []*rule }
	modes := map[string]*modeTemplates{}
	var order []string

	for _, el := range root.ChildElements() {
		if el.Space != nsXSL {
			if el.Space == "" {
				return fmt.Errorf("%s line %d: unexpected top-level element %s", file, el.Line, el.Name())
			}
			continue // user-defined data elements are ignored (XSLT 2.0 §3.6.2)
		}
		switch el.Local {
		case "output", "strip-space", "preserve-space":
		case "param":
			name, _ := el.Attr("name")
			g := &global{name: name}
			if _, ok := el.Attr("select"); ok {
				e, err := compile(el, "select")
				if err != nil {
					return err
				}
				g.expr = e
			}
			s.globals = append(s.globals, g)
		case "variable":
			name, _ := el.Attr("name")
			g := &global{name: name}
			if _, ok := el.Attr("select"); ok {
				e, err := compile(el, "select")
				if err != nil {
					return err
				}
				g.expr = e
			} else {
				parts, err := parseText(el)
				if err != nil {
					return err
				}
				g.text = parts
			}
			s.globals = append(s.globals, g)
		case "key", "function":
			return fmt.Errorf("%s line %d: xsl:%s is not supported", file, el.Line, el.Local)
		case "template":
			mode, _ := el.Attr("mode")
			match, _ := el.Attr("match")
			switch {
			case mode == "" && match == "/":
				var err error
				if order, err = processRoot(el); err != nil {
					return err
				}
				if t, ok := findSVRLTitle(el); ok {
					s.Title = t
				}
			case mode == "schematron-select-full-path":
				if err := s.setLocationStyle(el); err != nil {
					return err
				}
			case skeletonModes[mode]:
			case mode == "" && match == "text()":
				// skeleton: suppress text output in the default mode
			case mode == "":
				return fmt.Errorf("%s line %d: unexpected template without mode (match %q)", file, el.Line, match)
			default:
				if match == "text()" || match == "@*|node()" {
					continue // the skeleton's default rules
				}
				r, err := parseRule(el)
				if err != nil {
					return fmt.Errorf("%s: %w", file, err)
				}
				if modes[mode] == nil {
					modes[mode] = &modeTemplates{}
				}
				modes[mode].rules = append(modes[mode].rules, r)
			}
		default:
			return fmt.Errorf("%s line %d: unsupported top-level element xsl:%s", file, el.Line, el.Local)
		}
	}

	if len(order) == 0 {
		return fmt.Errorf("%s: no patterns are applied from the root template", file)
	}
	for _, m := range order {
		mt := modes[m]
		p := &pattern{mode: m}
		if mt != nil {
			p.rules = mt.rules
			slices.SortStableFunc(p.rules, func(a, b *rule) int {
				switch {
				case a.priority > b.priority:
					return -1
				case a.priority < b.priority:
					return 1
				}
				return 0
			})
			delete(modes, m)
		}
		s.patterns = append(s.patterns, p)
	}
	for m := range modes {
		return fmt.Errorf("%s: rules in mode %s are never applied", file, m)
	}
	return nil
}

func processRoot(tpl *xmltree.Node) ([]string, error) {
	var order []string
	var walk func(*xmltree.Node)
	walk = func(n *xmltree.Node) {
		for _, c := range n.ChildElements() {
			if c.Space == nsXSL && c.Local == "apply-templates" {
				if mode, ok := c.Attr("mode"); ok {
					if sel, _ := c.Attr("select"); sel == "/" {
						order = append(order, mode)
					}
				}
				continue
			}
			walk(c)
		}
	}
	walk(tpl)
	return order, nil
}

func findSVRLTitle(tpl *xmltree.Node) (string, bool) {
	for _, c := range tpl.ChildElements() {
		if c.Space == nsSVRL && c.Local == "schematron-output" {
			return c.Attr("title")
		}
	}
	return "", false
}

// patternExpr turns an XSLT match pattern into an expression selecting all
// matching nodes from the document node.
func patternExpr(p string) string {
	var parts []string
	depth := 0
	var quote rune
	start := 0
	for i, r := range p {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"':
			quote = r
		case r == '[' || r == '(':
			depth++
		case r == ']' || r == ')':
			depth--
		case r == '|' && depth == 0:
			parts = append(parts, p[start:i])
			start = i + 1
		}
	}
	parts = append(parts, p[start:])
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if !strings.HasPrefix(part, "/") {
			part = "//" + part
		}
		parts[i] = part
	}
	return strings.Join(parts, " | ")
}

func parseRule(tpl *xmltree.Node) (*rule, error) {
	match, _ := tpl.Attr("match")
	r := &rule{context: match}
	if p, ok := tpl.Attr("priority"); ok {
		f, err := strconv.ParseFloat(p, 64)
		if err != nil {
			return nil, fmt.Errorf("line %d: bad priority %q", tpl.Line, p)
		}
		r.priority = f
	}
	m, err := xpath.Compile(patternExpr(match), staticContext(tpl))
	if err != nil {
		return nil, fmt.Errorf("line %d: rule context: %w", tpl.Line, err)
	}
	r.match = m

	for _, c := range tpl.ChildElements() {
		switch {
		case c.Space == nsSVRL && c.Local == "fired-rule":
		case c.Space == nsXSL && c.Local == "apply-templates":
		case c.Space == nsXSL && c.Local == "variable":
			name, _ := c.Attr("name")
			in := instr{letName: name}
			if _, ok := c.Attr("select"); ok {
				if in.letExpr, err = compile(c, "select"); err != nil {
					return nil, err
				}
			} else if in.letText, err = parseText(c); err != nil {
				return nil, err
			}
			r.body = append(r.body, in)
		case c.Space == nsXSL && c.Local == "choose":
			in, err := parseAssert(c)
			if err != nil {
				return nil, err
			}
			r.body = append(r.body, in)
		case c.Space == nsXSL && c.Local == "if":
			in, err := parseReport(c)
			if err != nil {
				return nil, err
			}
			r.body = append(r.body, in)
		default:
			return nil, fmt.Errorf("line %d: unsupported element %s in rule %q", c.Line, c.Name(), match)
		}
	}
	return r, nil
}

func parseAssert(choose *xmltree.Node) (instr, error) {
	kids := choose.ChildElements()
	if len(kids) != 2 || kids[0].Local != "when" || kids[1].Local != "otherwise" || len(kids[0].ChildElements()) != 0 {
		return instr{}, fmt.Errorf("line %d: xsl:choose is not a skeleton assert", choose.Line)
	}
	test, err := compile(kids[0], "test")
	if err != nil {
		return instr{}, err
	}
	out := kids[1].ChildElements()
	if len(out) != 1 || out[0].Space != nsSVRL || out[0].Local != "failed-assert" {
		return instr{}, fmt.Errorf("line %d: assert without svrl:failed-assert", choose.Line)
	}
	in := instr{test: test}
	return in, fillMessage(&in, out[0])
}

func parseReport(ifEl *xmltree.Node) (instr, error) {
	test, err := compile(ifEl, "test")
	if err != nil {
		return instr{}, err
	}
	out := ifEl.ChildElements()
	if len(out) != 1 || out[0].Space != nsSVRL || out[0].Local != "successful-report" {
		return instr{}, fmt.Errorf("line %d: xsl:if is not a skeleton report", ifEl.Line)
	}
	in := instr{test: test, report: true}
	return in, fillMessage(&in, out[0])
}

func fillMessage(in *instr, el *xmltree.Node) error {
	set := func(name, value string) error {
		switch name {
		case "id":
			in.id = value
		case "flag":
			in.flag = value
		case "role":
			in.role = value
		case "test", "location", "see", "icon", "fpi", "subject":
		default:
			return fmt.Errorf("line %d: unsupported attribute %q on %s", el.Line, name, el.Name())
		}
		return nil
	}
	for _, a := range el.Attrs {
		if err := set(a.Local, a.Value); err != nil {
			return err
		}
	}
	for _, c := range el.ChildElements() {
		switch {
		case c.Space == nsXSL && c.Local == "attribute":
			name, _ := c.Attr("name")
			if name == "location" {
				continue // computed at runtime
			}
			parts, err := parseText(c)
			if err != nil {
				return err
			}
			for _, p := range parts {
				if p.expr != nil {
					return fmt.Errorf("line %d: computed attribute %q is not supported", c.Line, name)
				}
			}
			if err := set(name, joinLiterals(parts)); err != nil {
				return err
			}
		case c.Space == nsSVRL && c.Local == "text":
			parts, err := parseText(c)
			if err != nil {
				return err
			}
			in.text = parts
		case c.Space == nsSVRL && (c.Local == "diagnostic-reference" || c.Local == "property-reference"):
			// not part of the KoSIT report
		default:
			return fmt.Errorf("line %d: unsupported element %s in %s", c.Line, c.Name(), el.Name())
		}
	}
	return nil
}

func joinLiterals(parts []textPart) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.lit)
	}
	return b.String()
}

// parseText reads mixed content made of text, xsl:text and xsl:value-of.
func parseText(el *xmltree.Node) ([]textPart, error) {
	var parts []textPart
	for _, c := range el.Children {
		switch c.Kind {
		case xmltree.TextNode:
			parts = append(parts, textPart{lit: c.Value})
		case xmltree.CommentNode, xmltree.PINode:
		case xmltree.ElementNode:
			switch {
			case c.Space == nsXSL && c.Local == "text":
				parts = append(parts, textPart{lit: c.StringValue()})
			case c.Space == nsXSL && c.Local == "value-of":
				e, err := compile(c, "select")
				if err != nil {
					return nil, err
				}
				parts = append(parts, textPart{expr: e})
			default:
				return nil, fmt.Errorf("line %d: unsupported element %s in text content", c.Line, c.Name())
			}
		}
	}
	return parts, nil
}

// document loads a document() target relative to the stylesheet.
func (s *Schema) document(uri string) (*xmltree.Document, error) {
	if strings.Contains(uri, ":") {
		return nil, fmt.Errorf("document(%q): only relative references are allowed", uri)
	}
	p := path.Join(s.dir, uri)
	s.docsMu.Lock()
	defer s.docsMu.Unlock()
	if d, ok := s.docs[p]; ok {
		return d, nil
	}
	d, err := readXML(s.fsys, p)
	if err != nil {
		return nil, err
	}
	s.docs[p] = d
	return d, nil
}
