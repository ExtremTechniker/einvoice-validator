// Package xslt is an XSLT 2.0 processor for the subset that KoSIT report
// stylesheets (default-report.xsl and its customization layers) use:
// template rules with modes, priorities and import precedence, named
// templates, stylesheet functions, temporary trees, literal result
// elements, xsl:element/attribute/copy/copy-of/sequence/document/number,
// choose/if/for-each, variables and parameters. Anything else is rejected
// when the stylesheet is loaded, so a stylesheet is never run partially.
package xslt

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
	nsXSL = "http://www.w3.org/1999/XSL/Transform"
	nsFN  = "http://www.w3.org/2005/xpath-functions"
)

// xsltFunction implements the XSLT functions in the fn namespace that
// compiled Schematron uses.
func xsltFunction(local string, arity int) (xpath.Function, bool) {
	switch {
	case local == "system-property" && arity == 1:
		return func(_ *xpath.Env, a []xpath.Sequence) (xpath.Sequence, error) {
			name := ""
			if len(a[0]) > 0 {
				name = xpath.StringValue(a[0][0])
			}
			v := ""
			switch strings.TrimPrefix(name, "xsl:") {
			case "version":
				v = "2.0"
			case "vendor", "product-name":
				v = "einvoice-validator"
			case "vendor-url":
				v = "https://github.com/ExtremTechniker/einvoice-validator"
			case "product-version":
				v = "1"
			case "is-schema-aware", "supports-serialization", "supports-backwards-compatibility":
				v = "no"
			}
			return xpath.Sequence{xpath.String(v)}, nil
		}, true
	}
	return nil, false
}

// Stylesheet is a compiled stylesheet. It is safe for concurrent use.
type Stylesheet struct {
	file    string
	fsys    fs.FS
	rules   map[string][]*rule // mode -> rules, best first
	allMode []*rule            // rules with mode="#all"
	named   map[string]*template
	funcs   map[string]*function // "{uri}local#arity"
	globals map[string]*global   // name -> highest precedence declaration
	indent  bool

	docMu sync.Mutex
	docs  map[string]*xmltree.Document // document() targets: static files, parsed once
}

type rule struct {
	pat   *xpath.Pattern
	prio  float64
	prec  int
	order int
	tmpl  *template
}

type template struct {
	name   string
	params []*param
	body   seq
	where  string
}

type param struct {
	name     string
	sel      *xpath.Expr
	body     seq
	hasBody  bool
	as       string
	required bool
}

type function struct {
	name   string
	params []*param
	body   seq
	as     string
	where  string
}

type global struct {
	param
	isParam bool
	prec    int
	where   string
}

// Load compiles the stylesheet file (and what it imports) from fsys.
func Load(fsys fs.FS, file string) (*Stylesheet, error) {
	s := &Stylesheet{file: file, fsys: fsys, rules: map[string][]*rule{}, named: map[string]*template{}, funcs: map[string]*function{}, globals: map[string]*global{}}
	c := &compiler{s: s, loading: map[string]bool{}}
	if err := c.module(file); err != nil {
		return nil, err
	}
	// phase 2: compile declarations now that all function signatures are known
	for _, d := range c.decls {
		if err := c.declaration(d); err != nil {
			return nil, err
		}
	}
	less := func(a, b *rule) int { // best first
		switch {
		case a.prec != b.prec:
			return b.prec - a.prec
		case a.prio != b.prio:
			if a.prio > b.prio {
				return -1
			}
			return 1
		}
		return b.order - a.order
	}
	for m, rs := range s.rules {
		rs = append(rs, s.allMode...)
		slices.SortStableFunc(rs, less)
		s.rules[m] = rs
	}
	slices.SortStableFunc(s.allMode, less)
	return s, nil
}

type decl struct {
	el   *xmltree.Node
	prec int
	file string
}

type compiler struct {
	s       *Stylesheet
	prec    int
	order   int
	decls   []decl
	loading map[string]bool
}

func (c *compiler) module(file string) error {
	if c.loading[file] {
		return fmt.Errorf("%s: recursive import", file)
	}
	c.loading[file] = true
	defer delete(c.loading, file)
	data, err := fs.ReadFile(c.s.fsys, file)
	if err != nil {
		return err
	}
	doc, err := xmltree.Parse(data, file)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	root := doc.Element()
	if root == nil || root.Space != nsXSL || (root.Local != "stylesheet" && root.Local != "transform") {
		return fmt.Errorf("%s: not an XSLT stylesheet", file)
	}
	if v, _ := root.Attr("version"); v != "1.0" && v != "2.0" && v != "3.0" {
		return fmt.Errorf("%s: unsupported XSLT version %q", file, v)
	}
	for _, el := range root.ChildElements() {
		if el.Space == nsXSL && el.Local == "import" {
			href, _ := el.Attr("href")
			if err := c.module(path.Join(path.Dir(file), href)); err != nil {
				return err
			}
		}
	}
	c.prec++
	prec := c.prec
	return c.collect(root, file, prec)
}

// collect registers the top-level declarations of a module (and of the
// modules it includes, at the same precedence).
func (c *compiler) collect(root *xmltree.Node, file string, prec int) error {
	for _, el := range root.ChildElements() {
		if el.Space != nsXSL {
			continue // user-defined data elements (xd:doc …) are allowed and ignored
		}
		switch el.Local {
		case "import":
		case "include":
			href, _ := el.Attr("href")
			f := path.Join(path.Dir(file), href)
			data, err := fs.ReadFile(c.s.fsys, f)
			if err != nil {
				return err
			}
			doc, err := xmltree.Parse(data, f)
			if err != nil {
				return fmt.Errorf("%s: %w", f, err)
			}
			if err := c.collect(doc.Element(), f, prec); err != nil {
				return err
			}
		case "output":
			if m, ok := el.Attr("method"); ok && m != "xml" {
				return fmt.Errorf("%s line %d: xsl:output method %q is not supported", file, el.Line, m)
			}
			if v, ok := el.Attr("indent"); ok {
				c.s.indent = v == "yes"
			}
		case "template", "variable", "param":
			c.decls = append(c.decls, decl{el, prec, file})
		case "function":
			name, err := qname(el, attr(el, "name"), false)
			if err != nil {
				return fmt.Errorf("%s line %d: %w", file, el.Line, err)
			}
			arity := 0
			for _, p := range el.ChildElements() {
				if p.Space == nsXSL && p.Local == "param" {
					arity++
				}
			}
			// declarations are collected in ascending import precedence, so a
			// later one with the same signature overrides
			c.s.funcs[name+"#"+strconv.Itoa(arity)] = &function{name: name, where: fmt.Sprintf("%s line %d", file, el.Line)}
			c.decls = append(c.decls, decl{el, prec, file})
		default:
			return fmt.Errorf("%s line %d: xsl:%s is not supported", file, el.Line, el.Local)
		}
	}
	return nil
}

func attr(el *xmltree.Node, name string) string {
	v, _ := el.Attr(name)
	return v
}

// qname expands a lexical QName with the namespaces in scope at el into
// "{uri}local" (unprefixed: no namespace, unless useDefault).
func qname(el *xmltree.Node, lex string, useDefault bool) (string, error) {
	lex = strings.TrimSpace(lex)
	if lex == "" {
		return "", fmt.Errorf("missing name")
	}
	prefix, local, ok := strings.Cut(lex, ":")
	if !ok {
		prefix, local = "", lex
		if !useDefault {
			return local, nil
		}
	}
	uri, found := el.LookupNS(prefix)
	if !found {
		return "", fmt.Errorf("undeclared prefix %q in %q", prefix, lex)
	}
	if uri == "" {
		return local, nil
	}
	return "{" + uri + "}" + local, nil
}

func (c *compiler) where(d decl, el *xmltree.Node) string {
	return fmt.Sprintf("%s line %d", d.file, el.Line)
}

func (c *compiler) declaration(d decl) error {
	el := d.el
	switch el.Local {
	case "template":
		t := &template{where: c.where(d, el)}
		body, params, err := c.body(d, el, true)
		if err != nil {
			return err
		}
		t.body, t.params = body, params
		if n, ok := el.Attr("name"); ok {
			name, err := qname(el, n, false)
			if err != nil {
				return fmt.Errorf("%s: %w", t.where, err)
			}
			t.name = name
			c.s.named[name] = t // declarations come in ascending precedence: later ones win
		}
		if m, ok := el.Attr("match"); ok {
			pat, err := xpath.CompilePattern(m, c.static(el))
			if err != nil {
				return fmt.Errorf("%s: %w", t.where, err)
			}
			var prio *float64
			if p, ok := el.Attr("priority"); ok {
				f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
				if err != nil {
					return fmt.Errorf("%s: priority %q", t.where, p)
				}
				prio = &f
			}
			modes := strings.Fields(attr(el, "mode"))
			if len(modes) == 0 {
				modes = []string{"#default"}
			}
			for _, alt := range pat.Alternatives() {
				c.order++
				r := &rule{pat: alt, prio: alt.DefaultPriority(), prec: d.prec, order: c.order, tmpl: t}
				if prio != nil {
					r.prio = *prio
				}
				for _, m := range modes {
					switch m {
					case "#all":
						c.s.allMode = append(c.s.allMode, r)
					default:
						mode, err := modeName(el, m)
						if err != nil {
							return fmt.Errorf("%s: %w", t.where, err)
						}
						c.s.rules[mode] = append(c.s.rules[mode], r)
					}
				}
			}
		}
		if _, ok := el.Attr("match"); !ok && t.name == "" {
			return fmt.Errorf("%s: xsl:template without match or name", t.where)
		}
	case "variable", "param":
		p, err := c.param(d, el)
		if err != nil {
			return err
		}
		g := &global{param: *p, isParam: el.Local == "param", prec: d.prec, where: c.where(d, el)}
		if old, ok := c.s.globals[g.name]; !ok || old.prec <= g.prec {
			c.s.globals[g.name] = g
		}
	case "function":
		name, _ := qname(el, attr(el, "name"), false)
		body, params, err := c.body(d, el, true)
		if err != nil {
			return err
		}
		f := c.s.funcs[name+"#"+strconv.Itoa(len(params))]
		f.params, f.body, f.as = params, body, attr(el, "as")
	}
	return nil
}

func modeName(el *xmltree.Node, m string) (string, error) {
	if m == "#default" {
		return "", nil
	}
	return qname(el, m, false)
}

// static is the XPath static context of a stylesheet element.
func (c *compiler) static(el *xmltree.Node) *xpath.StaticContext {
	ns := el.InScopeNS()
	delete(ns, "")
	s := c.s
	base := ""
	if el.Doc != nil {
		base = el.Doc.URI
	}
	return &xpath.StaticContext{Namespaces: ns, BaseURI: base, Functions: func(uri, local string, arity int) (xpath.Function, bool) {
		if uri == nsFN {
			return xsltFunction(local, arity)
		}
		key := "{" + uri + "}" + local + "#" + strconv.Itoa(arity)
		if _, ok := s.funcs[key]; !ok {
			return nil, false
		}
		return func(env *xpath.Env, args []xpath.Sequence) (xpath.Sequence, error) {
			return s.funcs[key].call(env, args)
		}, true
	}}
}

func (c *compiler) expr(d decl, el *xmltree.Node, name string) (*xpath.Expr, error) {
	v, ok := el.Attr(name)
	if !ok {
		return nil, nil
	}
	e, err := xpath.Compile(v, c.static(el))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.where(d, el), err)
	}
	return e, nil
}

func (c *compiler) param(d decl, el *xmltree.Node) (*param, error) {
	name, err := qname(el, attr(el, "name"), false)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.where(d, el), err)
	}
	p := &param{name: name, as: attr(el, "as"), required: attr(el, "required") == "yes"}
	if attr(el, "tunnel") == "yes" {
		return nil, fmt.Errorf("%s: tunnel parameters are not supported", c.where(d, el))
	}
	if p.sel, err = c.expr(d, el, "select"); err != nil {
		return nil, err
	}
	body, _, err := c.body(d, el, false)
	if err != nil {
		return nil, err
	}
	if len(body) > 0 {
		if p.sel != nil {
			return nil, fmt.Errorf("%s: xsl:%s with both select and content", c.where(d, el), el.Local)
		}
		p.body, p.hasBody = body, true
	}
	return p, nil
}

// body compiles the sequence constructor of el; leading xsl:param elements
// are returned separately when allowParams.
func (c *compiler) body(d decl, el *xmltree.Node, allowParams bool) (seq, []*param, error) {
	var out seq
	var params []*param
	preserve := attr(el, "xml:space") == "preserve"
	for _, n := range el.Children {
		switch n.Kind {
		case xmltree.TextNode:
			if !preserve && strings.TrimSpace(n.Value) == "" {
				continue
			}
			out = append(out, &textInstr{s: n.Value})
		case xmltree.ElementNode:
			if n.Space == nsXSL && n.Local == "param" {
				if !allowParams || len(out) > 0 {
					return nil, nil, fmt.Errorf("%s: misplaced xsl:param", c.where(d, n))
				}
				p, err := c.param(d, n)
				if err != nil {
					return nil, nil, err
				}
				params = append(params, p)
				continue
			}
			in, err := c.instr(d, n)
			if err != nil {
				return nil, nil, err
			}
			if in != nil {
				out = append(out, in)
			}
		}
	}
	return out, params, nil
}

func (c *compiler) withParams(d decl, el *xmltree.Node) ([]*param, error) {
	var out []*param
	for _, n := range el.ChildElements() {
		if n.Space != nsXSL {
			return nil, fmt.Errorf("%s: unexpected element %s", c.where(d, n), n.Name())
		}
		switch n.Local {
		case "with-param":
			p, err := c.param(d, n)
			if err != nil {
				return nil, err
			}
			out = append(out, p)
		case "sort":
			return nil, fmt.Errorf("%s: xsl:sort is not supported", c.where(d, n))
		case "fallback":
		default:
			return nil, fmt.Errorf("%s: unexpected xsl:%s", c.where(d, n), n.Local)
		}
	}
	return out, nil
}

func (c *compiler) instr(d decl, el *xmltree.Node) (instr, error) {
	w := c.where(d, el)
	if el.Space != nsXSL {
		return c.literal(d, el)
	}
	need := func(name string) (*xpath.Expr, error) {
		e, err := c.expr(d, el, name)
		if err == nil && e == nil {
			err = fmt.Errorf("%s: xsl:%s requires @%s", w, el.Local, name)
		}
		return e, err
	}
	sub := func() (seq, error) {
		b, _, err := c.body(d, el, false)
		return b, err
	}
	switch el.Local {
	case "value-of":
		sel, err := c.expr(d, el, "select")
		if err != nil {
			return nil, err
		}
		body, err := sub()
		if err != nil {
			return nil, err
		}
		in := &valueOf{sel: sel, body: body, where: w}
		if s, ok := el.Attr("separator"); ok {
			if in.sep, err = c.avt(d, el, s); err != nil {
				return nil, err
			}
		}
		return in, nil
	case "text":
		var b strings.Builder
		for _, n := range el.Children {
			if n.Kind != xmltree.TextNode {
				return nil, fmt.Errorf("%s: xsl:text may only contain text", w)
			}
			b.WriteString(n.Value)
		}
		return &textInstr{s: b.String()}, nil
	case "apply-templates":
		sel, err := c.expr(d, el, "select")
		if err != nil {
			return nil, err
		}
		in := &applyTemplates{sel: sel, where: w}
		switch m := attr(el, "mode"); m {
		case "#current":
			in.current = true
		default:
			if in.mode, err = modeName(el, m); err != nil && m != "" {
				return nil, fmt.Errorf("%s: %w", w, err)
			}
		}
		in.params, err = c.withParams(d, el)
		return in, err
	case "next-match", "apply-imports":
		if el.Local == "apply-imports" {
			return nil, fmt.Errorf("%s: xsl:apply-imports is not supported", w)
		}
		params, err := c.withParams(d, el)
		return &nextMatch{params: params, where: w}, err
	case "call-template":
		name, err := qname(el, attr(el, "name"), false)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", w, err)
		}
		params, err := c.withParams(d, el)
		return &callTemplate{s: c.s, name: name, params: params, where: w}, err
	case "choose":
		ch := &choose{}
		for _, n := range el.ChildElements() {
			if n.Space != nsXSL {
				return nil, fmt.Errorf("%s: unexpected %s in xsl:choose", w, n.Name())
			}
			b, _, err := c.body(d, n, false)
			if err != nil {
				return nil, err
			}
			switch n.Local {
			case "when":
				t, err := c.expr(d, n, "test")
				if err != nil || t == nil {
					return nil, fmt.Errorf("%s: xsl:when needs @test (%v)", w, err)
				}
				ch.whens = append(ch.whens, when{t, b})
			case "otherwise":
				ch.otherwise = b
			default:
				return nil, fmt.Errorf("%s: unexpected xsl:%s in xsl:choose", w, n.Local)
			}
		}
		return ch, nil
	case "if":
		t, err := need("test")
		if err != nil {
			return nil, err
		}
		b, err := sub()
		return &ifInstr{test: t, body: b}, err
	case "for-each":
		sel, err := need("select")
		if err != nil {
			return nil, err
		}
		for _, n := range el.ChildElements() {
			if n.Space == nsXSL && n.Local == "sort" {
				return nil, fmt.Errorf("%s: xsl:sort is not supported", w)
			}
		}
		b, err := sub()
		return &forEach{sel: sel, body: b}, err
	case "variable":
		p, err := c.param(d, el)
		if err != nil {
			return nil, err
		}
		return &variable{p: p}, nil
	case "attribute", "element":
		name, err := c.avt(d, el, attr(el, "name"))
		if err != nil {
			return nil, err
		}
		var ns *avt
		if v, ok := el.Attr("namespace"); ok {
			if ns, err = c.avt(d, el, v); err != nil {
				return nil, err
			}
		}
		b, err := sub()
		if err != nil {
			return nil, err
		}
		scope := el.InScopeNS()
		if el.Local == "element" {
			return &elementInstr{name: name, ns: ns, scope: scope, body: b, where: w}, nil
		}
		in := &attributeInstr{name: name, ns: ns, scope: scope, body: b, where: w}
		if in.sel, err = c.expr(d, el, "select"); err != nil {
			return nil, err
		}
		if s, ok := el.Attr("separator"); ok {
			if in.sep, err = c.avt(d, el, s); err != nil {
				return nil, err
			}
		}
		return in, nil
	case "copy":
		b, err := sub()
		return &copyInstr{body: b}, err
	case "copy-of":
		sel, err := need("select")
		return &copyOf{sel: sel}, err
	case "sequence":
		sel, err := need("select")
		return &sequenceInstr{sel: sel}, err
	case "document":
		b, err := sub()
		return &documentInstr{body: b}, err
	case "comment":
		sel, err := c.expr(d, el, "select")
		if err != nil {
			return nil, err
		}
		b, err := sub()
		return &commentInstr{sel: sel, body: b}, err
	case "message":
		b, err := sub()
		return &message{body: b, terminate: attr(el, "terminate") == "yes", where: w}, err
	case "number":
		return c.number(d, el)
	case "fallback":
		return nil, nil
	}
	return nil, fmt.Errorf("%s: xsl:%s is not supported", w, el.Local)
}

func (c *compiler) number(d decl, el *xmltree.Node) (instr, error) {
	w := c.where(d, el)
	for _, a := range []string{"from", "value", "lang", "letter-value", "ordinal", "grouping-separator", "grouping-size"} {
		if _, ok := el.Attr(a); ok {
			return nil, fmt.Errorf("%s: xsl:number/@%s is not supported", w, a)
		}
	}
	n := &number{level: attr(el, "level"), format: attr(el, "format"), where: w}
	if n.level == "" {
		n.level = "single"
	}
	if n.level != "single" && n.level != "any" && n.level != "multiple" {
		return nil, fmt.Errorf("%s: xsl:number level=%q is not supported", w, n.level)
	}
	if n.format == "" {
		n.format = "1"
	}
	if strings.Trim(n.format, "0") != "1" {
		return nil, fmt.Errorf("%s: xsl:number format %q is not supported (only 1, 01, 001 …)", w, n.format)
	}
	var err error
	if n.sel, err = c.expr(d, el, "select"); err != nil {
		return nil, err
	}
	if v, ok := el.Attr("count"); ok {
		if n.count, err = xpath.CompilePattern(v, c.static(el)); err != nil {
			return nil, fmt.Errorf("%s: %w", w, err)
		}
	}
	return n, nil
}

// literal compiles a literal result element.
func (c *compiler) literal(d decl, el *xmltree.Node) (instr, error) {
	w := c.where(d, el)
	lit := &literalElem{space: el.Space, local: el.Local, prefix: el.Prefix}
	// namespace nodes copied to the result: in scope minus XSL and excluded ones
	excluded := map[string]bool{nsXSL: true}
	for e := el; e != nil; e = e.Parent {
		v := ""
		if e.Space == nsXSL {
			v = attr(e, "exclude-result-prefixes")
		} else {
			for _, a := range e.Attrs {
				if a.Space == nsXSL && a.Local == "exclude-result-prefixes" {
					v = a.Value
				}
			}
		}
		for _, p := range strings.Fields(v) {
			switch p {
			case "#all":
				for _, u := range e.InScopeNS() {
					excluded[u] = true
				}
			case "#default":
				u, _ := e.LookupNS("")
				excluded[u] = true
			default:
				if u, ok := e.LookupNS(p); ok {
					excluded[u] = true
				}
			}
		}
	}
	lit.ns = map[string]string{}
	for p, u := range el.InScopeNS() {
		if p != "xml" && !excluded[u] || u == el.Space && p == el.Prefix {
			lit.ns[p] = u
		}
	}
	for _, a := range el.Attrs {
		if a.Space == nsXSL {
			switch a.Local {
			case "exclude-result-prefixes", "extension-element-prefixes":
				continue
			}
			return nil, fmt.Errorf("%s: xsl:%s on a literal result element is not supported", w, a.Local)
		}
		v, err := c.avt(d, el, a.Value)
		if err != nil {
			return nil, err
		}
		lit.attrs = append(lit.attrs, literalAttr{space: a.Space, local: a.Local, prefix: a.Prefix, value: v})
	}
	b, _, err := c.body(d, el, false)
	lit.body = b
	return lit, err
}

// avt is an attribute value template.
type avt struct {
	parts []avtPart
}

type avtPart struct {
	lit string
	e   *xpath.Expr
}

func (c *compiler) avt(d decl, el *xmltree.Node, s string) (*avt, error) {
	a := &avt{}
	var lit strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		switch {
		case ch == '{' && i+1 < len(s) && s[i+1] == '{':
			lit.WriteByte('{')
			i++
		case ch == '}' && i+1 < len(s) && s[i+1] == '}':
			lit.WriteByte('}')
			i++
		case ch == '{':
			end := -1
			var quote byte
			for j := i + 1; j < len(s); j++ {
				switch {
				case quote != 0:
					if s[j] == quote {
						quote = 0
					}
				case s[j] == '"' || s[j] == '\'':
					quote = s[j]
				case s[j] == '}':
					end = j
				}
				if end >= 0 {
					break
				}
			}
			if end < 0 {
				return nil, fmt.Errorf("%s: unclosed { in attribute value template %q", c.where(d, el), s)
			}
			if lit.Len() > 0 {
				a.parts = append(a.parts, avtPart{lit: lit.String()})
				lit.Reset()
			}
			e, err := xpath.Compile(s[i+1:end], c.static(el))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", c.where(d, el), err)
			}
			a.parts = append(a.parts, avtPart{e: e})
			i = end
		case ch == '}':
			return nil, fmt.Errorf("%s: unescaped } in attribute value template %q", c.where(d, el), s)
		default:
			lit.WriteByte(ch)
		}
	}
	if lit.Len() > 0 || len(a.parts) == 0 {
		a.parts = append(a.parts, avtPart{lit: lit.String()})
	}
	return a, nil
}
