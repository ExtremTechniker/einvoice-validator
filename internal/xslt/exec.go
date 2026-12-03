package xslt

import (
	"errors"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
	"github.com/ExtremTechniker/einvoice-validator/internal/xpath"
)

// Transform applies the stylesheet to source and returns the principal
// result document. params binds global xsl:param values by name.
func (s *Stylesheet) Transform(source *xmltree.Document, params map[string]xpath.Sequence) (*xmltree.Document, error) {
	t := &transform{s: s, source: source, params: params, globals: map[string]xpath.Sequence{},
		busy: map[string]bool{}, numbers: map[*number]map[*xmltree.Node]int{}, docs: map[string]*xmltree.Document{}}
	for name, g := range s.globals {
		if g.isParam && g.required {
			if _, ok := params[name]; !ok {
				return nil, fmt.Errorf("%s: XTDE0050: no value for required parameter $%s", g.where, name)
			}
		}
	}
	x := &xc{t: t, item: source.Root, pos: 1, size: 1}
	var out []xpath.Item
	if err := x.applyTemplates(xpath.Sequence{source.Root}, "", nil, &out); err != nil {
		return nil, err
	}
	doc := xmltree.NewDocument("")
	if err := addContent(doc.Root, out); err != nil {
		return nil, err
	}
	doc.Renumber()
	return doc, nil
}

type transform struct {
	s       *Stylesheet
	source  *xmltree.Document
	params  map[string]xpath.Sequence
	globals map[string]xpath.Sequence
	busy    map[string]bool
	numbers map[*number]map[*xmltree.Node]int
	docs    map[string]*xmltree.Document
	depth   int
}

// xc is the dynamic context of an instruction.
type xc struct {
	t         *transform
	item      xpath.Item
	pos, size int
	mode      string
	vars      *scope
	rules     []*rule // candidate rules of the current template rule (for xsl:next-match)
	ruleIdx   int
	envp      *xpath.Env // cached XPath environment for vars (envFor)
	envFor    *scope
}

type scope struct {
	name   string
	value  xpath.Sequence
	parent *scope
}

func (x *xc) bind(name string, v xpath.Sequence) *xc {
	n := *x
	n.vars = &scope{name, v, x.vars}
	return &n
}

// vars implements xpath.Vars: locals, then globals (evaluated on first use).
type vars struct {
	s *scope
	t *transform
}

func (v vars) Lookup(name string) (xpath.Sequence, bool, error) {
	for s := v.s; s != nil; s = s.parent {
		if s.name == name {
			return s.value, true, nil
		}
	}
	return v.t.global(name)
}

func (t *transform) global(name string) (xpath.Sequence, bool, error) {
	if v, ok := t.globals[name]; ok {
		return v, true, nil
	}
	g, ok := t.s.globals[name]
	if !ok {
		return nil, false, nil
	}
	if g.isParam {
		if v, ok := t.params[name]; ok {
			t.globals[name] = v
			return v, true, nil
		}
	}
	if t.busy[name] {
		return nil, false, fmt.Errorf("%s: XTDE0640: circular definition of $%s", g.where, name)
	}
	t.busy[name] = true
	defer delete(t.busy, name)
	x := &xc{t: t, item: t.source.Root, pos: 1, size: 1}
	v, err := x.paramValue(&g.param)
	if err != nil {
		return nil, false, err
	}
	t.globals[name] = v
	return v, true, nil
}

func (x *xc) env() *xpath.Env {
	if x.envp == nil || x.envFor != x.vars {
		x.envp = &xpath.Env{Vars: vars{x.vars, x.t}, Document: x.t.document}
		x.envFor = x.vars
	}
	return x.envp
}

func (t *transform) document(uri string) (*xmltree.Document, error) {
	if strings.Contains(uri, ":") || strings.HasPrefix(uri, "/") {
		return nil, fmt.Errorf("document(%q): only relative references are allowed", uri)
	}
	p := path.Clean(uri) // relative references arrive resolved against the module (static base URI)
	s := t.s
	s.docMu.Lock()
	defer s.docMu.Unlock()
	if d, ok := s.docs[p]; ok {
		return d, nil
	}
	data, err := readFile(s, p)
	if err != nil {
		return nil, err
	}
	d, err := xmltree.Parse(data, p)
	if err != nil {
		return nil, err
	}
	if s.docs == nil {
		s.docs = map[string]*xmltree.Document{}
	}
	s.docs[p] = d // read only from here on; safe to share between transformations
	return d, nil
}

func (x *xc) eval(e *xpath.Expr) (xpath.Sequence, error) {
	return e.EvaluateIn(x.item, x.pos, x.size, x.item, x.env())
}

func (x *xc) evalString(e *xpath.Expr, sep string) (string, error) {
	s, err := x.eval(e)
	if err != nil {
		return "", err
	}
	return joinAtomized(s, sep), nil
}

func joinAtomized(s xpath.Sequence, sep string) string {
	parts := make([]string, 0, len(s))
	for _, it := range xpath.Atomize(s) {
		parts = append(parts, xpath.StringValue(it))
	}
	return strings.Join(parts, sep)
}

func (a *avt) eval(x *xc) (string, error) {
	var b strings.Builder
	for _, p := range a.parts {
		if p.e == nil {
			b.WriteString(p.lit)
			continue
		}
		s, err := x.evalString(p.e, " ")
		if err != nil {
			return "", err
		}
		b.WriteString(s)
	}
	return b.String(), nil
}

// ---- instructions ------------------------------------------------------------

type instr interface {
	exec(x *xc, out *[]xpath.Item) error
}

type seq []instr

func (s seq) exec(x *xc, out *[]xpath.Item) error {
	for _, in := range s {
		if v, ok := in.(*variable); ok {
			val, err := x.paramValue(v.p)
			if err != nil {
				return err
			}
			x = x.bind(v.p.name, val)
			continue
		}
		if err := in.exec(x, out); err != nil {
			return err
		}
	}
	return nil
}

// run evaluates a sequence constructor into a new item list.
func (s seq) run(x *xc) ([]xpath.Item, error) {
	var out []xpath.Item
	err := s.exec(x, &out)
	return out, err
}

type variable struct{ p *param }

func (v *variable) exec(*xc, *[]xpath.Item) error { return nil } // handled by seq

// paramValue computes the value of a variable/parameter declaration from
// its select or content (no content and no select: empty string for
// variables, as XSLT says for zero-length content).
func (x *xc) paramValue(p *param) (xpath.Sequence, error) {
	var v xpath.Sequence
	switch {
	case p.sel != nil:
		s, err := x.eval(p.sel)
		if err != nil {
			return nil, err
		}
		v = s
	case p.hasBody:
		items, err := p.body.run(x)
		if err != nil {
			return nil, err
		}
		if p.as == "" {
			// temporary tree
			doc := xmltree.NewDocument("")
			if err := addContent(doc.Root, items); err != nil {
				return nil, err
			}
			doc.Renumber()
			return xpath.Sequence{doc.Root}, nil
		}
		v = finish(items)
	default:
		if p.as == "" {
			return xpath.Sequence{xpath.String("")}, nil
		}
	}
	return convert(v, p.as)
}

// finish gives constructed parentless nodes an identity and document order.
func finish(items []xpath.Item) xpath.Sequence {
	for _, it := range items {
		if n, ok := it.(*xmltree.Node); ok && n.Doc == nil {
			xmltree.NewFragment(n)
		}
	}
	return xpath.Sequence(items)
}

// convert applies an "as" sequence type: atomic types atomize and cast
// untyped values; node types are taken as they are.
func convert(v xpath.Sequence, as string) (xpath.Sequence, error) {
	as = strings.TrimSpace(as)
	if !strings.HasPrefix(as, "xs:") {
		return v, nil
	}
	local := strings.TrimRight(strings.TrimPrefix(as, "xs:"), "?*+")
	out := make(xpath.Sequence, 0, len(v))
	for _, it := range xpath.Atomize(v) {
		a := it.(xpath.Atomic)
		if a.T == xpath.TUntyped || local == "string" {
			c, err := xpath.CastTo(a, local)
			if err != nil {
				return nil, err
			}
			a = c
		}
		out = append(out, a)
	}
	return out, nil
}

type textInstr struct{ s string }

func (t *textInstr) exec(_ *xc, out *[]xpath.Item) error {
	*out = append(*out, newText(t.s))
	return nil
}

func newText(s string) *xmltree.Node { return &xmltree.Node{Kind: xmltree.TextNode, Value: s} }

type valueOf struct {
	sel   *xpath.Expr
	body  seq
	sep   *avt
	where string
}

func (v *valueOf) exec(x *xc, out *[]xpath.Item) error {
	var s string
	switch {
	case v.sel != nil:
		sep := " "
		if v.sep != nil {
			var err error
			if sep, err = v.sep.eval(x); err != nil {
				return err
			}
		}
		str, err := x.evalString(v.sel, sep)
		if err != nil {
			return fmt.Errorf("%s: %w", v.where, err)
		}
		s = str
	default:
		items, err := v.body.run(x)
		if err != nil {
			return err
		}
		s = contentString(items)
	}
	*out = append(*out, newText(s))
	return nil
}

// contentString is the string value of constructed content: text nodes
// concatenated, adjacent atomic values separated by a space.
func contentString(items []xpath.Item) string {
	var b strings.Builder
	prevAtomic := false
	for _, it := range items {
		switch v := it.(type) {
		case xpath.Atomic:
			if prevAtomic {
				b.WriteByte(' ')
			}
			b.WriteString(xpath.StringValue(v))
			prevAtomic = true
		case *xmltree.Node:
			b.WriteString(v.StringValue())
			prevAtomic = false
		}
	}
	return b.String()
}

type applyTemplates struct {
	sel     *xpath.Expr
	mode    string
	current bool
	params  []*param
	where   string
}

func (a *applyTemplates) exec(x *xc, out *[]xpath.Item) error {
	var nodes xpath.Sequence
	if a.sel == nil {
		n, ok := x.item.(*xmltree.Node)
		if !ok {
			return fmt.Errorf("%s: XTTE0510: no context node for xsl:apply-templates", a.where)
		}
		for _, c := range n.Children {
			nodes = append(nodes, c)
		}
	} else {
		s, err := x.eval(a.sel)
		if err != nil {
			return fmt.Errorf("%s: %w", a.where, err)
		}
		nodes = s
	}
	mode := a.mode
	if a.current {
		mode = x.mode
	}
	params, err := x.withParams(a.params)
	if err != nil {
		return err
	}
	return x.applyTemplates(nodes, mode, params, out)
}

func (x *xc) withParams(ps []*param) (map[string]xpath.Sequence, error) {
	if len(ps) == 0 {
		return nil, nil
	}
	m := make(map[string]xpath.Sequence, len(ps))
	for _, p := range ps {
		v, err := x.paramValue(p)
		if err != nil {
			return nil, err
		}
		m[p.name] = v
	}
	return m, nil
}

const maxDepth = 2000

func (x *xc) applyTemplates(nodes xpath.Sequence, mode string, params map[string]xpath.Sequence, out *[]xpath.Item) error {
	x.t.depth++
	defer func() { x.t.depth-- }()
	if x.t.depth > maxDepth {
		return errors.New("XTDE0560: template recursion too deep")
	}
	rules, ok := x.t.s.rules[mode]
	if !ok {
		rules = x.t.s.allMode
	}
	for i, it := range nodes {
		n, ok := it.(*xmltree.Node)
		if !ok {
			return fmt.Errorf("XTTE0520: xsl:apply-templates selected an atomic value")
		}
		nx := &xc{t: x.t, item: n, pos: i + 1, size: len(nodes), mode: mode}
		if err := nx.applyFrom(n, rules, 0, params, out); err != nil {
			return err
		}
	}
	return nil
}

// applyFrom invokes the best rule from rules[from:] that matches n (or the
// built-in rule) with n as context.
func (x *xc) applyFrom(n *xmltree.Node, rules []*rule, from int, params map[string]xpath.Sequence, out *[]xpath.Item) error {
	for i := from; i < len(rules); i++ {
		r := rules[i]
		ok, err := r.pat.Matches(n, x.env())
		if err != nil {
			return fmt.Errorf("%s: %w", r.tmpl.where, err)
		}
		if ok {
			nx := *x
			nx.rules, nx.ruleIdx = rules, i
			return nx.invoke(r.tmpl, params, out)
		}
	}
	nx := *x
	nx.rules = nil
	return nx.builtin(n, params, out)
}

type nextMatch struct {
	params []*param
	where  string
}

func (m *nextMatch) exec(x *xc, out *[]xpath.Item) error {
	n, ok := x.item.(*xmltree.Node)
	if !ok || x.rules == nil {
		return fmt.Errorf("%s: XTDE0560: xsl:next-match without a current template rule", m.where)
	}
	params, err := x.withParams(m.params)
	if err != nil {
		return err
	}
	x.t.depth++
	defer func() { x.t.depth-- }()
	if x.t.depth > maxDepth {
		return errors.New("XTDE0560: template recursion too deep")
	}
	return x.applyFrom(n, x.rules, x.ruleIdx+1, params, out)
}

// builtin is the built-in template rule.
func (x *xc) builtin(n *xmltree.Node, params map[string]xpath.Sequence, out *[]xpath.Item) error {
	switch n.Kind {
	case xmltree.DocumentNode, xmltree.ElementNode:
		kids := make(xpath.Sequence, len(n.Children))
		for i, c := range n.Children {
			kids[i] = c
		}
		return x.applyTemplates(kids, x.mode, params, out)
	case xmltree.TextNode, xmltree.AttributeNode:
		*out = append(*out, newText(n.StringValue()))
	}
	return nil
}

func (x *xc) invoke(t *template, params map[string]xpath.Sequence, out *[]xpath.Item) error {
	nx := *x
	nx.vars = nil
	for _, p := range t.params {
		v, ok := params[p.name]
		var err error
		switch {
		case ok:
			v, err = convert(v, p.as)
		case p.required:
			return fmt.Errorf("%s: XTDE0700: no value for required parameter $%s", t.where, p.name)
		default:
			v, err = nx.paramValue(p)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", t.where, err)
		}
		nx.vars = &scope{p.name, v, nx.vars}
	}
	if err := t.body.exec(&nx, out); err != nil {
		return err
	}
	return nil
}

type callTemplate struct {
	s      *Stylesheet
	name   string
	params []*param
	where  string
}

func (c *callTemplate) exec(x *xc, out *[]xpath.Item) error {
	t, ok := x.t.s.named[c.name]
	if !ok {
		return fmt.Errorf("%s: XTSE0650: no template named %s", c.where, c.name)
	}
	params, err := x.withParams(c.params)
	if err != nil {
		return err
	}
	x.t.depth++
	defer func() { x.t.depth-- }()
	if x.t.depth > maxDepth {
		return errors.New("XTDE0560: template recursion too deep")
	}
	nx := *x
	nx.rules = nil
	return nx.invoke(t, params, out)
}

type when struct {
	test *xpath.Expr
	body seq
}

type choose struct {
	whens     []when
	otherwise seq
}

func (c *choose) exec(x *xc, out *[]xpath.Item) error {
	for _, w := range c.whens {
		s, err := x.eval(w.test)
		if err != nil {
			return err
		}
		ok, err := xpath.EBV(s)
		if err != nil {
			return err
		}
		if ok {
			return w.body.exec(x, out)
		}
	}
	return c.otherwise.exec(x, out)
}

type ifInstr struct {
	test *xpath.Expr
	body seq
}

func (i *ifInstr) exec(x *xc, out *[]xpath.Item) error {
	s, err := x.eval(i.test)
	if err != nil {
		return err
	}
	ok, err := xpath.EBV(s)
	if err != nil || !ok {
		return err
	}
	return i.body.exec(x, out)
}

type forEach struct {
	sel  *xpath.Expr
	body seq
}

func (f *forEach) exec(x *xc, out *[]xpath.Item) error {
	s, err := x.eval(f.sel)
	if err != nil {
		return err
	}
	for i, it := range s {
		nx := *x
		nx.item, nx.pos, nx.size = it, i+1, len(s)
		nx.rules = nil
		if err := f.body.exec(&nx, out); err != nil {
			return err
		}
	}
	return nil
}

// resolveName turns the (evaluated) lexical name of xsl:element/attribute
// into namespace, local name and prefix.
func resolveName(lex string, ns *avt, scope map[string]string, x *xc, isAttr bool) (space, local, prefix string, err error) {
	lex = strings.TrimSpace(lex)
	prefix, local, ok := strings.Cut(lex, ":")
	if !ok {
		prefix, local = "", lex
	}
	if local == "" || strings.ContainsAny(local, " :{}") {
		return "", "", "", fmt.Errorf("XTDE0820: invalid name %q", lex)
	}
	if ns != nil {
		space, err = ns.eval(x)
		return space, local, prefix, err
	}
	if prefix == "" && isAttr {
		return "", local, "", nil
	}
	uri, found := scope[prefix]
	if !found && prefix != "" {
		return "", "", "", fmt.Errorf("XTDE0830: undeclared prefix %q in %q", prefix, lex)
	}
	return uri, local, prefix, nil
}

type elementInstr struct {
	name  *avt
	ns    *avt
	scope map[string]string
	body  seq
	where string
}

func (e *elementInstr) exec(x *xc, out *[]xpath.Item) error {
	lex, err := e.name.eval(x)
	if err != nil {
		return err
	}
	space, local, prefix, err := resolveName(lex, e.ns, e.scope, x, false)
	if err != nil {
		return fmt.Errorf("%s: %w", e.where, err)
	}
	el := &xmltree.Node{Kind: xmltree.ElementNode, Space: space, Local: local, Prefix: prefix}
	items, err := e.body.run(x)
	if err != nil {
		return err
	}
	if err := addContent(el, items); err != nil {
		return fmt.Errorf("%s: %w", e.where, err)
	}
	*out = append(*out, el)
	return nil
}

type attributeInstr struct {
	name  *avt
	ns    *avt
	scope map[string]string
	sel   *xpath.Expr
	sep   *avt
	body  seq
	where string
}

func (a *attributeInstr) exec(x *xc, out *[]xpath.Item) error {
	lex, err := a.name.eval(x)
	if err != nil {
		return err
	}
	space, local, prefix, err := resolveName(lex, a.ns, a.scope, x, true)
	if err != nil {
		return fmt.Errorf("%s: %w", a.where, err)
	}
	var v string
	if a.sel != nil {
		sep := " "
		if a.sep != nil {
			if sep, err = a.sep.eval(x); err != nil {
				return err
			}
		}
		if v, err = x.evalString(a.sel, sep); err != nil {
			return fmt.Errorf("%s: %w", a.where, err)
		}
	} else {
		items, err := a.body.run(x)
		if err != nil {
			return err
		}
		v = contentString(items)
	}
	*out = append(*out, &xmltree.Node{Kind: xmltree.AttributeNode, Space: space, Local: local, Prefix: prefix, Value: v})
	return nil
}

type literalElem struct {
	space, local, prefix string
	ns                   map[string]string
	attrs                []literalAttr
	body                 seq
}

type literalAttr struct {
	space, local, prefix string
	value                *avt
}

func (l *literalElem) exec(x *xc, out *[]xpath.Item) error {
	el := &xmltree.Node{Kind: xmltree.ElementNode, Space: l.space, Local: l.local, Prefix: l.prefix}
	if len(l.ns) > 0 {
		el.NS = make(map[string]string, len(l.ns))
		for p, u := range l.ns {
			el.NS[p] = u
		}
	}
	for _, a := range l.attrs {
		v, err := a.value.eval(x)
		if err != nil {
			return err
		}
		el.Attrs = append(el.Attrs, &xmltree.Node{Kind: xmltree.AttributeNode, Space: a.space, Local: a.local, Prefix: a.prefix, Value: v, Parent: el})
	}
	items, err := l.body.run(x)
	if err != nil {
		return err
	}
	if err := addContent(el, items); err != nil {
		return err
	}
	*out = append(*out, el)
	return nil
}

type copyInstr struct{ body seq }

func (c *copyInstr) exec(x *xc, out *[]xpath.Item) error {
	switch v := x.item.(type) {
	case xpath.Atomic:
		*out = append(*out, v)
		return nil
	case *xmltree.Node:
		switch v.Kind {
		case xmltree.ElementNode:
			el := &xmltree.Node{Kind: xmltree.ElementNode, Space: v.Space, Local: v.Local, Prefix: v.Prefix, NS: inScope(v)}
			items, err := c.body.run(x)
			if err != nil {
				return err
			}
			if err := addContent(el, items); err != nil {
				return err
			}
			*out = append(*out, el)
		case xmltree.DocumentNode:
			d := &xmltree.Node{Kind: xmltree.DocumentNode}
			items, err := c.body.run(x)
			if err != nil {
				return err
			}
			if err := addContent(d, items); err != nil {
				return err
			}
			*out = append(*out, d)
		default:
			*out = append(*out, shallow(v))
		}
		return nil
	}
	return errors.New("XTTE0945: xsl:copy without context item")
}

func inScope(n *xmltree.Node) map[string]string {
	m := n.InScopeNS()
	delete(m, "xml")
	return m
}

type copyOf struct{ sel *xpath.Expr }

func (c *copyOf) exec(x *xc, out *[]xpath.Item) error {
	s, err := x.eval(c.sel)
	if err != nil {
		return err
	}
	for _, it := range s {
		if n, ok := it.(*xmltree.Node); ok {
			*out = append(*out, deepCopy(n, true))
		} else {
			*out = append(*out, it)
		}
	}
	return nil
}

type sequenceInstr struct{ sel *xpath.Expr }

func (s *sequenceInstr) exec(x *xc, out *[]xpath.Item) error {
	v, err := x.eval(s.sel)
	if err != nil {
		return err
	}
	*out = append(*out, v...)
	return nil
}

type documentInstr struct{ body seq }

func (d *documentInstr) exec(x *xc, out *[]xpath.Item) error {
	items, err := d.body.run(x)
	if err != nil {
		return err
	}
	doc := xmltree.NewDocument("")
	if err := addContent(doc.Root, items); err != nil {
		return err
	}
	doc.Renumber()
	*out = append(*out, doc.Root)
	return nil
}

type commentInstr struct {
	sel  *xpath.Expr
	body seq
}

func (c *commentInstr) exec(x *xc, out *[]xpath.Item) error {
	var s string
	if c.sel != nil {
		v, err := x.evalString(c.sel, " ")
		if err != nil {
			return err
		}
		s = v
	} else {
		items, err := c.body.run(x)
		if err != nil {
			return err
		}
		s = contentString(items)
	}
	*out = append(*out, &xmltree.Node{Kind: xmltree.CommentNode, Value: s})
	return nil
}

type message struct {
	body      seq
	terminate bool
	where     string
}

func (m *message) exec(x *xc, _ *[]xpath.Item) error {
	if !m.terminate {
		return nil
	}
	items, err := m.body.run(x)
	if err != nil {
		return err
	}
	return fmt.Errorf("%s: XTMM9000: processing terminated by xsl:message: %s", m.where, strings.TrimSpace(contentString(items)))
}

type number struct {
	sel    *xpath.Expr
	count  *xpath.Pattern
	level  string
	format string
	where  string
}

func (n *number) exec(x *xc, out *[]xpath.Item) error {
	var node *xmltree.Node
	if n.sel != nil {
		s, err := x.eval(n.sel)
		if err != nil {
			return err
		}
		if len(s) != 1 {
			return fmt.Errorf("%s: XTTE1000: xsl:number/@select must select one node", n.where)
		}
		node, _ = s[0].(*xmltree.Node)
	} else {
		node, _ = x.item.(*xmltree.Node)
	}
	if node == nil {
		return fmt.Errorf("%s: XTTE0990: xsl:number needs a node", n.where)
	}
	matches := func(m *xmltree.Node) (bool, error) {
		if n.count == nil { // same kind and name as the node
			return m.Kind == node.Kind && m.Local == node.Local && m.Space == node.Space, nil
		}
		return n.count.Matches(m, x.env())
	}
	var v int
	switch n.level {
	case "any":
		if n.count == nil {
			return fmt.Errorf("%s: xsl:number level=any needs @count", n.where)
		}
		idx, ok := x.t.numbers[n]
		if !ok || idx[node] == 0 {
			// number every matching node of the tree once, in document order
			idx = map[*xmltree.Node]int{}
			k := 0
			var walk func(m *xmltree.Node) error
			walk = func(m *xmltree.Node) error {
				ok, err := matches(m)
				if err != nil {
					return err
				}
				if ok {
					k++
					idx[m] = k
				}
				for _, a := range m.Attrs {
					if ok, err := matches(a); err != nil {
						return err
					} else if ok {
						k++
						idx[a] = k
					}
				}
				for _, c := range m.Children {
					if err := walk(c); err != nil {
						return err
					}
				}
				return nil
			}
			if err := walk(node.Root()); err != nil {
				return err
			}
			x.t.numbers[n] = idx
		}
		v = idx[node]
	case "multiple":
		var parts []string
		for a := node; a != nil; a = a.Parent {
			ok, err := matches(a)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			k := 1
			if p := a.Parent; p != nil && a.Kind != xmltree.AttributeNode {
				for _, s := range p.Children {
					if s == a {
						break
					}
					if ok, err := matches(s); err != nil {
						return err
					} else if ok {
						k++
					}
				}
			}
			s := strconv.Itoa(k)
			if len(s) < len(n.format) {
				s = strings.Repeat("0", len(n.format)-len(s)) + s
			}
			parts = append([]string{s}, parts...)
		}
		*out = append(*out, newText(strings.Join(parts, ".")))
		return nil
	default: // single
		var target *xmltree.Node
		for a := node; a != nil; a = a.Parent {
			ok, err := matches(a)
			if err != nil {
				return err
			}
			if ok {
				target = a
				break
			}
		}
		if target != nil {
			v = 1
			if p := target.Parent; p != nil && target.Kind != xmltree.AttributeNode {
				for _, s := range p.Children {
					if s == target {
						break
					}
					if ok, err := matches(s); err != nil {
						return err
					} else if ok {
						v++
					}
				}
			}
		}
	}
	if v == 0 {
		*out = append(*out, newText(""))
		return nil
	}
	s := strconv.Itoa(v)
	if len(s) < len(n.format) {
		s = strings.Repeat("0", len(n.format)-len(s)) + s
	}
	*out = append(*out, newText(s))
	return nil
}

// call runs a stylesheet function.
func (f *function) call(env *xpath.Env, args []xpath.Sequence) (xpath.Sequence, error) {
	v, ok := env.Vars.(vars)
	if !ok {
		return nil, fmt.Errorf("%s: stylesheet function called outside a transformation", f.where)
	}
	x := &xc{t: v.t}
	for i, p := range f.params {
		a, err := convert(args[i], p.as)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.where, err)
		}
		x = x.bind(p.name, a)
	}
	x.t.depth++
	defer func() { x.t.depth-- }()
	if x.t.depth > maxDepth {
		return nil, errors.New("XTDE0560: function recursion too deep")
	}
	items, err := f.body.run(x)
	if err != nil {
		return nil, err
	}
	return convert(finish(items), f.as)
}

// ---- result tree construction -----------------------------------------------

// addContent appends constructed content to an element or document node:
// attributes become attributes (before any child), document nodes add their
// children, nodes are copied, adjacent atomic values become one text node
// separated by spaces, adjacent text nodes merge, empty text disappears.
func addContent(parent *xmltree.Node, items []xpath.Item) error {
	prevAtomic := false
	appendText := func(s string) {
		if s == "" {
			return
		}
		if k := len(parent.Children); k > 0 && parent.Children[k-1].Kind == xmltree.TextNode {
			parent.Children[k-1].Value += s
			return
		}
		parent.Children = append(parent.Children, &xmltree.Node{Kind: xmltree.TextNode, Value: s, Parent: parent})
	}
	for _, it := range items {
		switch v := it.(type) {
		case xpath.Atomic:
			s := xpath.StringValue(v)
			if prevAtomic {
				s = " " + s
			}
			appendText(s)
			prevAtomic = true
			continue
		case *xmltree.Node:
			switch v.Kind {
			case xmltree.AttributeNode:
				if parent.Kind != xmltree.ElementNode {
					return errors.New("XTDE0420: attribute added to a document node")
				}
				if len(parent.Children) > 0 {
					return fmt.Errorf("XTDE0410: attribute %s added after child nodes", v.Local)
				}
				a := shallow(v)
				a.Parent = parent
				replaced := false
				for i, old := range parent.Attrs {
					if old.Space == a.Space && old.Local == a.Local {
						parent.Attrs[i] = a
						replaced = true
					}
				}
				if !replaced {
					parent.Attrs = append(parent.Attrs, a)
				}
			case xmltree.DocumentNode:
				var kids []xpath.Item
				for _, c := range v.Children {
					kids = append(kids, c)
				}
				if err := addContent(parent, kids); err != nil {
					return err
				}
			case xmltree.TextNode:
				appendText(v.Value)
			default:
				c := deepCopy(v, v.Doc != nil)
				c.Parent = parent
				parent.Children = append(parent.Children, c)
			}
		}
		prevAtomic = false
	}
	return nil
}

func shallow(n *xmltree.Node) *xmltree.Node {
	return &xmltree.Node{Kind: n.Kind, Space: n.Space, Local: n.Local, Prefix: n.Prefix, Value: n.Value}
}

// deepCopy copies a node; withScope copies the namespaces in scope at an
// element of an existing tree (copy-namespaces="yes").
func deepCopy(n *xmltree.Node, withScope bool) *xmltree.Node {
	c := shallow(n)
	if n.Kind == xmltree.ElementNode {
		if withScope {
			c.NS = inScope(n)
		} else if len(n.NS) > 0 {
			c.NS = make(map[string]string, len(n.NS))
			for p, u := range n.NS {
				c.NS[p] = u
			}
		}
	}
	for _, a := range n.Attrs {
		ca := shallow(a)
		ca.Parent = c
		c.Attrs = append(c.Attrs, ca)
	}
	for _, ch := range n.Children {
		cc := deepCopy(ch, false)
		cc.Parent = c
		c.Children = append(c.Children, cc)
	}
	return c
}
