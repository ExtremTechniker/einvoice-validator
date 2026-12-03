package xpath

// Support for an XSLT processor built on this engine: stylesheet functions,
// match patterns, "instance of", format-dateTime and exported helpers.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

// Function is a function defined outside XPath (xsl:function). It has no
// context item; args are the evaluated arguments.
type Function func(env *Env, args []Sequence) (Sequence, error)

type userCall struct {
	name string
	fn   Function
	args []expr
}

func (u *userCall) eval(c *ctx) (Sequence, error) {
	vals := make([]Sequence, len(u.args))
	for i, a := range u.args {
		v, err := a.eval(c)
		if err != nil {
			return nil, err
		}
		vals[i] = v
	}
	return u.fn(c.env, vals)
}

// ---- exported helpers ------------------------------------------------------

// Atomize returns the typed values of a sequence (nodes become untypedAtomic).
func Atomize(s Sequence) Sequence { return atomize(s) }

// StringValue is the string value of an item.
func StringValue(it Item) string { return stringValue(it) }

// String, Integer and Boolean make atomic values.
func String(s string) Atomic { return str(s) }
func Integer(n int64) Atomic { return intSeq(n)[0].(Atomic) }
func Boolean(b bool) Atomic  { return boolean(b) }

// CastTo casts an atomic value to the xs: type named local (string, integer,
// boolean, decimal, double, untypedAtomic, anyURI).
func CastTo(a Atomic, local string) (Atomic, error) {
	t, ok := xsTypes[local]
	if !ok {
		return a, fmt.Errorf("unsupported type xs:%s", local)
	}
	return cast(a, t)
}

// ---- patterns --------------------------------------------------------------

// Pattern is an XSLT match pattern (a union of path patterns made of child
// and attribute steps separated by / or //, optionally starting with / or //).
type Pattern struct {
	src  string
	alts []*pathPattern
}

type pathPattern struct {
	treeRoot bool // the pattern root() (XSLT 3.0): the root node of any tree
	root     bool // the pattern "/" (document node)
	absolute bool // starts with / (first step's parent is the document node)
	steps    []patStep
	filters  []expr // predicates of a parenthesized pattern: (a | b)[p]
}

type patStep struct {
	axis  axis // axisChild or axisAttribute
	test  nodeTest
	preds []expr
	desc  bool // preceded by //: any ancestor may match the previous step
}

// Source returns the pattern text.
func (p *Pattern) Source() string { return p.src }

// CompilePattern parses an XSLT 2.0 match pattern.
func CompilePattern(src string, sc *StaticContext) (*Pattern, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, fmt.Errorf("pattern %q: %w", abbreviate(src), err)
	}
	p := &parser{toks: toks, sc: sc}
	root, err := p.parseExpr()
	if err == nil && p.peek().kind != tEOF {
		err = p.errorf("unexpected %s", p.peek())
	}
	if err != nil {
		return nil, fmt.Errorf("pattern %q: %w", abbreviate(src), err)
	}
	pat := &Pattern{src: src}
	if err := pat.add(root); err != nil {
		return nil, fmt.Errorf("pattern %q: %w", abbreviate(src), err)
	}
	return pat, nil
}

func (pat *Pattern) add(e expr) error {
	if s, ok := e.(*setExpr); ok && s.op == "union" {
		if err := pat.add(s.l); err != nil {
			return err
		}
		return pat.add(s.r)
	}
	if pe, ok := e.(*parenExpr); ok {
		return pat.add(pe.e)
	}
	if fe, ok := e.(*filterExpr); ok {
		if _, isParen := fe.primary.(*parenExpr); isParen {
			inner := &Pattern{}
			if err := inner.add(fe.primary); err != nil {
				return err
			}
			for _, a := range inner.alts {
				a.filters = append(append([]expr{}, a.filters...), fe.preds...)
				pat.alts = append(pat.alts, a)
			}
			return nil
		}
	}
	if fc, ok := e.(*funcCall); ok && fc.name == "root" && len(fc.args) == 0 {
		pat.alts = append(pat.alts, &pathPattern{treeRoot: true})
		return nil
	}
	var flat []expr
	var flatten func(e expr)
	flatten = func(e expr) {
		if p, ok := e.(*pathExpr); ok {
			flatten(p.l)
			flatten(p.r)
			return
		}
		flat = append(flat, e)
	}
	flatten(e)
	// a parenthesized pattern at the start, (a | b)[p]/c: one alternative
	// per inner path, continued with the rest
	starts := []*pathPattern{{}}
	if len(flat) > 1 {
		head := flat[0]
		var preds []expr
		if fe, ok := head.(*filterExpr); ok {
			head, preds = fe.primary, fe.preds
		}
		if pe, ok := head.(*parenExpr); ok {
			inner := &Pattern{}
			if err := inner.add(pe.e); err != nil {
				return err
			}
			starts = nil
			for _, a := range inner.alts {
				if a.treeRoot || a.root || len(a.steps) == 0 {
					return fmt.Errorf("unsupported pattern construct")
				}
				c := &pathPattern{absolute: a.absolute, steps: append([]patStep{}, a.steps...)}
				last := &c.steps[len(c.steps)-1]
				last.preds = append(append(append([]expr{}, last.preds...), a.filters...), preds...)
				starts = append(starts, c)
			}
			flat = flat[1:]
		}
	}
	for _, pp := range starts {
		continued := len(pp.steps) > 0
		desc := false
		for i, x := range flat {
			switch s := x.(type) {
			case *rootExpr:
				if i != 0 || continued {
					return fmt.Errorf("unexpected root in pattern")
				}
				pp.absolute = true
				if len(flat) == 1 {
					pp.root = true
				}
			case *stepExpr:
				switch {
				case s.axis == axisDescendantOrSelf && s.test.kind == testAnyNode && len(s.preds) == 0 && i+1 < len(flat):
					desc = true // the "//" between two steps
					continue
				case s.axis == axisDescendant:
					pp.steps = append(pp.steps, patStep{axis: axisChild, test: s.test, preds: s.preds, desc: true})
				case s.axis == axisChild || s.axis == axisAttribute:
					pp.steps = append(pp.steps, patStep{axis: s.axis, test: s.test, preds: s.preds, desc: desc})
				default:
					return fmt.Errorf("axis not allowed in a pattern")
				}
				desc = false
			default:
				return fmt.Errorf("unsupported pattern construct")
			}
		}
		pat.alts = append(pat.alts, pp)
	}
	return nil
}

// Alternatives splits a union pattern into its path patterns (XSLT treats
// each as a separate template rule with its own default priority).
func (p *Pattern) Alternatives() []*Pattern {
	out := make([]*Pattern, len(p.alts))
	for i, a := range p.alts {
		out[i] = &Pattern{src: p.src, alts: []*pathPattern{a}}
	}
	return out
}

// DefaultPriority is the XSLT 2.0 default priority of a single path pattern.
func (p *Pattern) DefaultPriority() float64 {
	if len(p.alts) != 1 {
		return 0.5
	}
	a := p.alts[0]
	if a.root {
		return -0.5
	}
	if len(a.steps) != 1 || a.absolute || len(a.filters) > 0 || a.treeRoot {
		return 0.5
	}
	s := a.steps[0]
	if len(s.preds) > 0 {
		return 0.5
	}
	t := s.test
	switch t.kind {
	case testName:
		switch {
		case t.anyLocal && t.anySpace:
			return -0.5
		case t.anyLocal || t.anySpace:
			return -0.25
		}
		return 0
	case testElement, testAttribute:
		if t.typed {
			if t.anyLocal && t.anySpace {
				return 0
			}
			return 0.25
		}
		if t.anyLocal && t.anySpace {
			return -0.5
		}
		return 0
	}
	return -0.5 // node(), text(), comment(), document-node() …
}

// Matches reports whether node n matches the pattern.
func (p *Pattern) Matches(n *xmltree.Node, env *Env) (bool, error) {
	if env == nil {
		env = &Env{}
	}
	for _, a := range p.alts {
		ok, err := a.matches(n, env)
		if ok || err != nil {
			return ok, err
		}
	}
	return false, nil
}

func (pp *pathPattern) matches(n *xmltree.Node, env *Env) (bool, error) {
	ok, err := pp.matchesPath(n, env)
	if !ok || err != nil || len(pp.filters) == 0 {
		return ok, err
	}
	c := &ctx{item: n, pos: 1, size: 1, env: env, current: n}
	cands := Sequence{n}
	for _, f := range pp.filters {
		if cands, err = applyPredicate(c, cands, f); err != nil || len(cands) == 0 {
			return false, err
		}
	}
	return true, nil
}

func (pp *pathPattern) matchesPath(n *xmltree.Node, env *Env) (bool, error) {
	if pp.treeRoot {
		return n.Parent == nil, nil
	}
	if pp.root {
		return n.Kind == xmltree.DocumentNode, nil
	}
	return pp.matchStep(len(pp.steps)-1, n, env)
}

func (pp *pathPattern) matchStep(i int, n *xmltree.Node, env *Env) (bool, error) {
	s := &pp.steps[i]
	if n.Kind == xmltree.DocumentNode || (s.axis == axisAttribute) != (n.Kind == xmltree.AttributeNode) {
		return false, nil
	}
	if !s.test.matches(n, s.axis) {
		return false, nil
	}
	if len(s.preds) > 0 {
		// fast path: a predicate that needs no position is a test of n alone
		fast := true
		c := &ctx{item: n, pos: -1, size: -1, env: env, current: n}
		for _, pr := range s.preds {
			if lit, ok := pr.(*literal); ok && lit.v.T.numeric() {
				fast = false
				break
			}
			v, err := pr.eval(c)
			if err == errNeedPosition {
				fast = false
				break
			}
			if err != nil {
				return false, err
			}
			if len(v) == 1 {
				if a, ok := v[0].(Atomic); ok && a.T.numeric() {
					fast = false
					break
				}
			}
			ok, err := ebv(v)
			if err != nil {
				return false, err
			}
			if !ok {
				return false, nil
			}
		}
		if fast {
			goto parentCheck
		}
	}
	if len(s.preds) > 0 {
		var cands Sequence
		if n.Parent == nil {
			cands = Sequence{n}
		} else {
			cands = toSeq(axisNodes(n.Parent, s.axis, &s.test, nil))
		}
		c := &ctx{item: n, pos: 1, size: 1, env: env, current: n}
		for _, pr := range s.preds {
			var err error
			if cands, err = applyPredicate(c, cands, pr); err != nil {
				return false, err
			}
		}
		found := false
		for _, it := range cands {
			if it == n {
				found = true
				break
			}
		}
		if !found {
			return false, nil
		}
	}
parentCheck:
	parent := n.Parent
	if i == 0 {
		switch {
		case !pp.absolute:
			return true, nil
		case s.desc:
			return n.Doc != nil && rootOf(n).Kind == xmltree.DocumentNode, nil
		}
		return parent != nil && parent.Kind == xmltree.DocumentNode, nil
	}
	if parent == nil {
		return false, nil
	}
	if !s.desc {
		return pp.matchStep(i-1, parent, env)
	}
	for a := parent; a != nil; a = a.Parent {
		ok, err := pp.matchStep(i-1, a, env)
		if ok || err != nil {
			return ok, err
		}
	}
	return false, nil
}

func rootOf(n *xmltree.Node) *xmltree.Node {
	for n.Parent != nil {
		n = n.Parent
	}
	return n
}

// errNeedPosition is returned by position()/last() when a pattern predicate
// is tried without a known position (fast path); the matcher then computes it.
var errNeedPosition = &Error{Code: "INTERNAL", Msg: "position needed"}

// ---- instance of -----------------------------------------------------------

type seqType struct {
	empty    bool // empty-sequence()
	any      bool // item()
	node     *nodeTest
	docElem  bool // document-node(element()): must have an element child
	atomic   AType
	isAtomic bool
	occ      byte // 0, '?', '*', '+'
}

type instanceExpr struct {
	e expr
	t seqType
}

func (p *parser) parseSequenceType() (seqType, error) {
	var st seqType
	t := p.peek()
	if t.kind != tName {
		return st, p.errorf("expected a sequence type, found %s", t)
	}
	switch {
	case t.val == "empty-sequence":
		p.next()
		if err := p.expectSym("("); err != nil {
			return st, err
		}
		st.empty = true
		return st, p.expectSym(")")
	case t.val == "item" && p.peekAt(1).val == "(":
		p.next()
		p.next()
		st.any = true
		if err := p.expectSym(")"); err != nil {
			return st, err
		}
	case t.val == "document-node" && p.peekAt(1).val == "(":
		p.next()
		p.next()
		st.node = &nodeTest{kind: testDocument}
		if !p.isSym(")") {
			if _, err := p.parseNodeTest(axisChild); err != nil { // element(…)
				return st, err
			}
			st.docElem = true
		}
		if err := p.expectSym(")"); err != nil {
			return st, err
		}
	case kindTests[t.val] && p.peekAt(1).val == "(":
		nt, err := p.parseNodeTest(axisChild)
		if err != nil {
			return st, err
		}
		st.node = &nt
	default:
		at, _, err := p.parseSingleType()
		if err != nil {
			return st, err
		}
		st.atomic, st.isAtomic = at, true
		p.i-- // parseSingleType consumed a trailing "?"; re-read it as occurrence below
		if !p.isSym("?") {
			p.i++
		}
	}
	if p.isSym("?") || p.isSym("+") || (p.peek().kind == tStar) {
		st.occ = p.next().val[0]
	}
	return st, nil
}

func (t seqType) itemMatches(it Item) bool {
	switch {
	case t.any:
		return true
	case t.node != nil:
		n, ok := it.(*xmltree.Node)
		if !ok || !t.node.matches(n, axisChild) && !(t.node.kind == testAttribute && n.Kind == xmltree.AttributeNode && t.node.nameMatches(n)) {
			return false
		}
		if t.docElem {
			for _, c := range n.Children {
				if c.Kind == xmltree.ElementNode {
					return true
				}
			}
			return false
		}
		return true
	case t.isAtomic:
		a, ok := it.(Atomic)
		if !ok {
			return false
		}
		return a.T == t.atomic || t.atomic == TDecimal && a.T == TInteger
	}
	return false
}

func (e *instanceExpr) eval(c *ctx) (Sequence, error) {
	s, err := e.e.eval(c)
	if err != nil {
		return nil, err
	}
	t := e.t
	if t.empty {
		return boolSeq(len(s) == 0), nil
	}
	switch {
	case len(s) == 0 && (t.occ == 0 || t.occ == '+'):
		return boolSeq(false), nil
	case len(s) > 1 && (t.occ == 0 || t.occ == '?'):
		return boolSeq(false), nil
	}
	for _, it := range s {
		if !t.itemMatches(it) {
			return boolSeq(false), nil
		}
	}
	return boolSeq(true), nil
}

// ---- format-dateTime -------------------------------------------------------

// fnFormatDateTime implements format-dateTime($value, $picture) for the
// components D M Y H h m s f with optional width/presentation modifiers
// ([D01], [M01], [Y0001], [H01], [m01], [s01], [f001]). Language, calendar and
// place arguments are not supported.
func fnFormatDateTime(c *ctx, a []expr) (Sequence, error) {
	v, err := a[0].eval(c)
	if err != nil || len(v) == 0 {
		return nil, err
	}
	s := strings.TrimSpace(stringValue(atomize(v)[0]))
	var t time.Time
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05.999999999", "2006-01-02"} {
		if t, err = time.Parse(layout, s); err == nil {
			break
		}
	}
	if err != nil {
		return nil, errorf("FORG0001", "Invalid dateTime value %q", s)
	}
	pic, err := stringArg(c, a[1], "the picture of format-dateTime()")
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	for i := 0; i < len(pic); i++ {
		ch := pic[i]
		switch {
		case ch == '[' && i+1 < len(pic) && pic[i+1] == '[':
			b.WriteByte('[')
			i++
		case ch == ']' && i+1 < len(pic) && pic[i+1] == ']':
			b.WriteByte(']')
			i++
		case ch == '[':
			j := strings.IndexByte(pic[i:], ']')
			if j < 0 {
				return nil, errorf("XTDE1340", "Unclosed [ in picture %q", pic)
			}
			marker := strings.Join(strings.Fields(pic[i+1:i+j]), "")
			i += j
			if marker == "" {
				return nil, errorf("XTDE1340", "Empty component in picture %q", pic)
			}
			var n int
			def := ""
			switch marker[0] {
			case 'Y':
				n = t.Year()
			case 'M':
				n = int(t.Month())
			case 'D':
				n = t.Day()
			case 'H':
				n = t.Hour()
			case 'h':
				n = t.Hour() % 12
				if n == 0 {
					n = 12
				}
			case 'm':
				n, def = t.Minute(), "01"
			case 's':
				n, def = t.Second(), "01"
			case 'f':
				n, def = t.Nanosecond()/1e6, "001"
			default:
				return nil, errorf("XTDE1340", "Unsupported component [%s] in picture %q", marker, pic)
			}
			mod := marker[1:]
			if mod == "" {
				mod = def
			}
			out := strconv.Itoa(n)
			if mod != "" && strings.Trim(mod, "0123456789") == "" && len(out) < len(mod) {
				out = strings.Repeat("0", len(mod)-len(out)) + out
			}
			b.WriteString(out)
		default:
			b.WriteByte(ch)
		}
	}
	return strSeq(b.String()), nil
}

// EvaluateIn evaluates e with a full focus: context item, position, size and
// the XSLT current() item.
func (e *Expr) EvaluateIn(item Item, pos, size int, current Item, env *Env) (Sequence, error) {
	if env == nil {
		env = &Env{}
	}
	c := &ctx{item: item, pos: pos, size: size, env: env, current: current}
	return e.root.eval(c)
}
