package xpath

import (
	"fmt"
	"strings"
)

// StaticContext holds what an expression is compiled against.
type StaticContext struct {
	// Namespaces maps prefixes to URIs for name tests and functions.
	Namespaces map[string]string
	// Functions resolves functions outside the fn: and xs: namespaces
	// (stylesheet functions). Optional.
	Functions func(uri, local string, arity int) (Function, bool)
	// BaseURI is the static base URI (a slash separated path of the module
	// the expression is in); fn:document/fn:doc resolve relative references
	// against it. Optional.
	BaseURI string
}

// Expr is a compiled expression.
type Expr struct {
	src  string
	root expr
}

// Source returns the expression text.
func (e *Expr) Source() string { return e.src }

// Compile parses an XPath 2.0 expression.
func Compile(src string, sc *StaticContext) (*Expr, error) {
	toks, err := lex(src)
	if err != nil {
		return nil, fmt.Errorf("xpath %q: %w", abbreviate(src), err)
	}
	p := &parser{toks: toks, sc: sc}
	root, err := p.parseExpr()
	if err == nil && p.peek().kind != tEOF {
		err = p.errorf("unexpected %s", p.peek())
	}
	if err != nil {
		return nil, fmt.Errorf("xpath %q: %w", abbreviate(src), err)
	}
	return &Expr{src: src, root: root}, nil
}

// MustCompile is Compile that panics, for tests and constants.
func MustCompile(src string, sc *StaticContext) *Expr {
	e, err := Compile(src, sc)
	if err != nil {
		panic(err)
	}
	return e
}

func abbreviate(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 120 {
		return s[:120] + "…"
	}
	return s
}

type parser struct {
	toks []token
	i    int
	sc   *StaticContext
}

func (p *parser) peek() token { return p.toks[p.i] }
func (p *parser) peekAt(n int) token {
	if p.i+n < len(p.toks) {
		return p.toks[p.i+n]
	}
	return p.toks[len(p.toks)-1]
}
func (p *parser) next() token {
	t := p.toks[p.i]
	if t.kind != tEOF {
		p.i++
	}
	return t
}

func (p *parser) errorf(format string, args ...any) error {
	return fmt.Errorf("at offset %d: %s", p.peek().pos, fmt.Sprintf(format, args...))
}

func (p *parser) isSym(v string) bool {
	t := p.peek()
	return t.kind == tSym && t.val == v
}

func (p *parser) isKeyword(v string) bool {
	t := p.peek()
	return t.kind == tName && t.val == v
}

func (p *parser) expectSym(v string) error {
	if !p.isSym(v) {
		return p.errorf("expected %q, found %s", v, p.peek())
	}
	p.next()
	return nil
}

func (p *parser) expectKeyword(v string) error {
	if !p.isKeyword(v) {
		return p.errorf("expected %q, found %s", v, p.peek())
	}
	p.next()
	return nil
}

func (p *parser) resolvePrefix(prefix string) (string, error) {
	if prefix == "xml" {
		return nsXML, nil
	}
	if p.sc != nil {
		if uri, ok := p.sc.Namespaces[prefix]; ok {
			return uri, nil
		}
	}
	return "", p.errorf("undeclared namespace prefix %q", prefix)
}

const (
	nsXML = "http://www.w3.org/XML/1998/namespace"
	nsXS  = "http://www.w3.org/2001/XMLSchema"
	nsFN  = "http://www.w3.org/2005/xpath-functions"
)

// Expr ::= ExprSingle ("," ExprSingle)*
func (p *parser) parseExpr() (expr, error) {
	first, err := p.parseExprSingle()
	if err != nil {
		return nil, err
	}
	if !p.isSym(",") {
		return first, nil
	}
	items := []expr{first}
	for p.isSym(",") {
		p.next()
		e, err := p.parseExprSingle()
		if err != nil {
			return nil, err
		}
		items = append(items, e)
	}
	return &seqExpr{items: items}, nil
}

func (p *parser) parseExprSingle() (expr, error) {
	t := p.peek()
	if t.kind == tName {
		nxt := p.peekAt(1)
		switch {
		case t.val == "for" && nxt.kind == tVar:
			return p.parseFor()
		case (t.val == "some" || t.val == "every") && nxt.kind == tVar:
			return p.parseQuantified()
		case t.val == "if" && nxt.kind == tSym && nxt.val == "(":
			return p.parseIf()
		}
	}
	return p.parseOr()
}

func (p *parser) parseBindings(sep string) ([]binding, error) {
	var bs []binding
	for {
		v := p.next()
		if v.kind != tVar {
			return nil, p.errorf("expected variable, found %s", v)
		}
		if err := p.expectKeyword("in"); err != nil {
			return nil, err
		}
		e, err := p.parseExprSingle()
		if err != nil {
			return nil, err
		}
		bs = append(bs, binding{name: p.varName(v.val), in: e})
		if !p.isSym(",") {
			break
		}
		p.next()
	}
	return bs, p.expectKeyword(sep)
}

func (p *parser) parseFor() (expr, error) {
	p.next()
	bs, err := p.parseBindings("return")
	if err != nil {
		return nil, err
	}
	ret, err := p.parseExprSingle()
	if err != nil {
		return nil, err
	}
	return &forExpr{bindings: bs, ret: ret}, nil
}

func (p *parser) parseQuantified() (expr, error) {
	every := p.next().val == "every"
	bs, err := p.parseBindings("satisfies")
	if err != nil {
		return nil, err
	}
	sat, err := p.parseExprSingle()
	if err != nil {
		return nil, err
	}
	return &quantExpr{every: every, bindings: bs, sat: sat}, nil
}

func (p *parser) parseIf() (expr, error) {
	p.next()
	if err := p.expectSym("("); err != nil {
		return nil, err
	}
	cond, err := p.parseExpr()
	if err != nil {
		return nil, err
	}
	if err := p.expectSym(")"); err != nil {
		return nil, err
	}
	if err := p.expectKeyword("then"); err != nil {
		return nil, err
	}
	then, err := p.parseExprSingle()
	if err != nil {
		return nil, err
	}
	if err := p.expectKeyword("else"); err != nil {
		return nil, err
	}
	els, err := p.parseExprSingle()
	if err != nil {
		return nil, err
	}
	return &ifExpr{cond: cond, then: then, els: els}, nil
}

func (p *parser) parseOr() (expr, error) {
	l, err := p.parseAnd()
	if err != nil {
		return nil, err
	}
	for p.isKeyword("or") {
		p.next()
		r, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		l = &orExpr{l: l, r: r}
	}
	return l, nil
}

func (p *parser) parseAnd() (expr, error) {
	l, err := p.parseComparison()
	if err != nil {
		return nil, err
	}
	for p.isKeyword("and") {
		p.next()
		r, err := p.parseComparison()
		if err != nil {
			return nil, err
		}
		l = &andExpr{l: l, r: r}
	}
	return l, nil
}

var generalComps = map[string]bool{"=": true, "!=": true, "<": true, "<=": true, ">": true, ">=": true}
var valueComps = map[string]string{"eq": "=", "ne": "!=", "lt": "<", "le": "<=", "gt": ">", "ge": ">="}

func (p *parser) parseComparison() (expr, error) {
	l, err := p.parseRange()
	if err != nil {
		return nil, err
	}
	t := p.peek()
	switch {
	case t.kind == tSym && generalComps[t.val]:
		p.next()
		r, err := p.parseRange()
		if err != nil {
			return nil, err
		}
		return &generalComp{op: t.val, l: l, r: r}, nil
	case t.kind == tName && valueComps[t.val] != "":
		p.next()
		r, err := p.parseRange()
		if err != nil {
			return nil, err
		}
		return &valueComp{op: valueComps[t.val], l: l, r: r}, nil
	case t.kind == tName && t.val == "is", t.kind == tSym && (t.val == "<<" || t.val == ">>"):
		p.next()
		r, err := p.parseRange()
		if err != nil {
			return nil, err
		}
		return &nodeComp{op: t.val, l: l, r: r}, nil
	}
	return l, nil
}

func (p *parser) parseRange() (expr, error) {
	l, err := p.parseAdditive()
	if err != nil {
		return nil, err
	}
	if p.isKeyword("to") {
		p.next()
		r, err := p.parseAdditive()
		if err != nil {
			return nil, err
		}
		return &rangeExpr{l: l, r: r}, nil
	}
	return l, nil
}

func (p *parser) parseAdditive() (expr, error) {
	l, err := p.parseMultiplicative()
	if err != nil {
		return nil, err
	}
	for p.isSym("+") || p.isSym("-") {
		op := p.next().val
		r, err := p.parseMultiplicative()
		if err != nil {
			return nil, err
		}
		l = &arithExpr{op: op, l: l, r: r}
	}
	return l, nil
}

func (p *parser) parseMultiplicative() (expr, error) {
	l, err := p.parseUnion()
	if err != nil {
		return nil, err
	}
	for {
		t := p.peek()
		var op string
		switch {
		case t.kind == tStar:
			op = "*"
		case t.kind == tName && (t.val == "div" || t.val == "idiv" || t.val == "mod"):
			op = t.val
		default:
			return l, nil
		}
		p.next()
		r, err := p.parseUnion()
		if err != nil {
			return nil, err
		}
		l = &arithExpr{op: op, l: l, r: r}
	}
}

func (p *parser) parseUnion() (expr, error) {
	l, err := p.parseIntersect()
	if err != nil {
		return nil, err
	}
	for p.isSym("|") || p.isKeyword("union") {
		p.next()
		r, err := p.parseIntersect()
		if err != nil {
			return nil, err
		}
		l = &setExpr{op: "union", l: l, r: r}
	}
	return l, nil
}

func (p *parser) parseIntersect() (expr, error) {
	l, err := p.parseInstanceOf()
	if err != nil {
		return nil, err
	}
	for p.isKeyword("intersect") || p.isKeyword("except") {
		op := p.next().val
		r, err := p.parseInstanceOf()
		if err != nil {
			return nil, err
		}
		l = &setExpr{op: op, l: l, r: r}
	}
	return l, nil
}

func (p *parser) parseInstanceOf() (expr, error) {
	e, err := p.parseCastable()
	if err != nil {
		return nil, err
	}
	if p.isKeyword("instance") && p.peekAt(1).kind == tName && p.peekAt(1).val == "of" {
		p.next()
		p.next()
		st, err := p.parseSequenceType()
		if err != nil {
			return nil, err
		}
		return &instanceExpr{e: e, t: st}, nil
	}
	if p.isKeyword("instance") || p.isKeyword("treat") {
		return nil, p.errorf("%q expressions are not supported", p.peek().val)
	}
	return e, nil
}

func (p *parser) parseSingleType() (AType, bool, error) {
	t := p.next()
	if t.kind != tName {
		return 0, false, p.errorf("expected type name, found %s", t)
	}
	prefix, local, ok := strings.Cut(t.val, ":")
	if !ok {
		return 0, false, p.errorf("unknown type %q", t.val)
	}
	uri, err := p.resolvePrefix(prefix)
	if err != nil {
		return 0, false, err
	}
	at, known := xsTypes[local]
	if uri != nsXS || !known {
		return 0, false, p.errorf("unsupported type %q", t.val)
	}
	optional := false
	if p.isSym("?") {
		p.next()
		optional = true
	}
	return at, optional, nil
}

var xsTypes = map[string]AType{
	"string": TString, "boolean": TBoolean, "decimal": TDecimal, "integer": TInteger,
	"double": TDouble, "float": TDouble, "untypedAtomic": TUntyped, "anyURI": TAnyURI, "date": TDate,
}

func (p *parser) parseCastable() (expr, error) {
	e, err := p.parseCast()
	if err != nil {
		return nil, err
	}
	if p.isKeyword("castable") {
		p.next()
		if err := p.expectKeyword("as"); err != nil {
			return nil, err
		}
		t, opt, err := p.parseSingleType()
		if err != nil {
			return nil, err
		}
		return &castExpr{e: e, t: t, optional: opt, castable: true}, nil
	}
	return e, nil
}

func (p *parser) parseCast() (expr, error) {
	e, err := p.parseUnary()
	if err != nil {
		return nil, err
	}
	if p.isKeyword("cast") {
		p.next()
		if err := p.expectKeyword("as"); err != nil {
			return nil, err
		}
		t, opt, err := p.parseSingleType()
		if err != nil {
			return nil, err
		}
		return &castExpr{e: e, t: t, optional: opt}, nil
	}
	return e, nil
}

func (p *parser) parseUnary() (expr, error) {
	neg := false
	unary := false
	for p.isSym("-") || p.isSym("+") {
		unary = true
		if p.next().val == "-" {
			neg = !neg
		}
	}
	e, err := p.parsePath()
	if err != nil {
		return nil, err
	}
	if unary {
		return &unaryExpr{neg: neg, e: e}, nil
	}
	return e, nil
}

// descOrSelf is descendant-or-self::node(), the expansion of "//".
func descOrSelf() *stepExpr {
	return &stepExpr{axis: axisDescendantOrSelf, test: nodeTest{kind: testAnyNode}}
}

func (p *parser) parsePath() (expr, error) {
	switch {
	case p.isSym("/"):
		p.next()
		if !p.startsStep() {
			return &rootExpr{}, nil
		}
		rel, err := p.parseRelativePath()
		if err != nil {
			return nil, err
		}
		return &pathExpr{l: &rootExpr{}, r: rel}, nil
	case p.isSym("//"):
		p.next()
		rel, err := p.parseRelativePath()
		if err != nil {
			return nil, err
		}
		return &pathExpr{l: &rootExpr{}, r: joinDescendant(rel)}, nil
	}
	return p.parseRelativePath()
}

// joinDescendant builds descendant-or-self::node()/rel, rewriting a leading
// predicate-free child step into a descendant step.
func joinDescendant(rel expr) expr {
	// rel may be a pathExpr chain whose leftmost element is the first step
	if pe, ok := rel.(*pathExpr); ok {
		return &pathExpr{l: joinDescendant(pe.l), r: pe.r}
	}
	if st, ok := rel.(*stepExpr); ok && st.axis == axisChild && len(st.preds) == 0 {
		return &stepExpr{axis: axisDescendant, test: st.test}
	}
	return &pathExpr{l: descOrSelf(), r: rel}
}

// startsStep reports whether the next token can begin a step (after a lone "/").
func (p *parser) startsStep() bool {
	t := p.peek()
	switch t.kind {
	case tName, tStar, tVar, tString, tInteger, tDecimal, tDouble:
		return true
	case tSym:
		return t.val == "@" || t.val == "." || t.val == ".." || t.val == "("
	}
	return false
}

func (p *parser) parseRelativePath() (expr, error) {
	l, err := p.parseStep()
	if err != nil {
		return nil, err
	}
	for p.isSym("/") || p.isSym("//") {
		desc := p.next().val == "//"
		r, err := p.parseStep()
		if err != nil {
			return nil, err
		}
		if desc {
			l = &pathExpr{l: l, r: joinDescendant(r)}
		} else {
			l = &pathExpr{l: l, r: r}
		}
	}
	return l, nil
}

var axes = map[string]axis{
	"child": axisChild, "descendant": axisDescendant, "attribute": axisAttribute, "self": axisSelf,
	"descendant-or-self": axisDescendantOrSelf, "following-sibling": axisFollowingSibling,
	"following": axisFollowing, "parent": axisParent, "ancestor": axisAncestor,
	"preceding-sibling": axisPrecedingSibling, "preceding": axisPreceding, "ancestor-or-self": axisAncestorOrSelf,
}

var kindTests = map[string]bool{
	"node": true, "text": true, "comment": true, "processing-instruction": true,
	"element": true, "attribute": true, "document-node": true,
}

func (p *parser) parseStep() (expr, error) {
	t := p.peek()

	// abbreviated steps
	if t.kind == tSym {
		switch t.val {
		case "..":
			p.next()
			return &stepExpr{axis: axisParent, test: nodeTest{kind: testAnyNode}}, nil
		case "@":
			p.next()
			test, err := p.parseNodeTest(axisAttribute)
			if err != nil {
				return nil, err
			}
			return p.withPredicates(&stepExpr{axis: axisAttribute, test: test})
		}
	}

	if t.kind == tName {
		nxt := p.peekAt(1)
		if nxt.kind == tSym && nxt.val == "::" {
			ax, ok := axes[t.val]
			if !ok {
				return nil, p.errorf("unknown axis %q", t.val)
			}
			p.next()
			p.next()
			test, err := p.parseNodeTest(ax)
			if err != nil {
				return nil, err
			}
			return p.withPredicates(&stepExpr{axis: ax, test: test})
		}
		isCall := nxt.kind == tSym && nxt.val == "("
		if !isCall || kindTests[t.val] {
			test, err := p.parseNodeTest(axisChild)
			if err != nil {
				return nil, err
			}
			ax := axisChild
			if test.kind == testAttribute {
				ax = axisAttribute
			}
			return p.withPredicates(&stepExpr{axis: ax, test: test})
		}
	}
	if t.kind == tStar {
		test, err := p.parseNodeTest(axisChild)
		if err != nil {
			return nil, err
		}
		return p.withPredicates(&stepExpr{axis: axisChild, test: test})
	}

	prim, err := p.parsePrimary()
	if err != nil {
		return nil, err
	}
	if !p.isSym("[") {
		return prim, nil
	}
	preds, err := p.parsePredicates()
	if err != nil {
		return nil, err
	}
	return &filterExpr{primary: prim, preds: preds}, nil
}

func (p *parser) withPredicates(s *stepExpr) (expr, error) {
	preds, err := p.parsePredicates()
	if err != nil {
		return nil, err
	}
	s.preds = preds
	return s, nil
}

func (p *parser) parsePredicates() ([]expr, error) {
	var preds []expr
	for p.isSym("[") {
		p.next()
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		if err := p.expectSym("]"); err != nil {
			return nil, err
		}
		preds = append(preds, e)
	}
	return preds, nil
}

func (p *parser) parseNodeTest(ax axis) (nodeTest, error) {
	t := p.next()
	if t.kind == tStar {
		return nodeTest{kind: testName, anySpace: true, anyLocal: true}, nil
	}
	if t.kind != tName {
		return nodeTest{}, p.errorf("expected node test, found %s", t)
	}
	if p.isSym("(") && kindTests[t.val] {
		p.next()
		var nt nodeTest
		switch t.val {
		case "node":
			nt.kind = testAnyNode
		case "text":
			nt.kind = testText
		case "comment":
			nt.kind = testComment
		case "processing-instruction":
			nt.kind = testPI
			if a := p.peek(); a.kind == tName || a.kind == tString {
				p.next()
				nt.local = a.val
			}
		case "document-node":
			nt.kind = testDocument
		case "element", "attribute":
			nt.kind = testElement
			if t.val == "attribute" {
				nt.kind = testAttribute
			}
			nt.anySpace, nt.anyLocal = true, true
			if a := p.peek(); a.kind == tName || a.kind == tStar {
				p.next()
				if a.kind == tName {
					sp, loc, err := p.splitName(a.val, t.val == "element")
					if err != nil {
						return nt, err
					}
					nt.space, nt.local, nt.anySpace, nt.anyLocal = sp, loc, false, false
				}
				if p.isSym(",") { // type annotation: documents here are untyped
					p.next()
					tn := p.next()
					if tn.kind != tName {
						return nt, p.errorf("expected type name, found %s", tn)
					}
					_, tl, _ := strings.Cut(tn.val, ":")
					nt.typed = true
					nt.never = tl != "untyped" && tl != "anyType" && tl != "untypedAtomic" && tl != "anySimpleType"
					if p.isSym("?") {
						p.next()
					}
				}
			}
		}
		return nt, p.expectSym(")")
	}

	nt := nodeTest{kind: testName}
	switch {
	case strings.HasPrefix(t.val, "*:"):
		nt.anySpace = true
		nt.local = t.val[2:]
	case strings.HasSuffix(t.val, ":*"):
		uri, err := p.resolvePrefix(strings.TrimSuffix(t.val, ":*"))
		if err != nil {
			return nt, err
		}
		nt.space = uri
		nt.anyLocal = true
	default:
		sp, loc, err := p.splitName(t.val, ax != axisAttribute)
		if err != nil {
			return nt, err
		}
		nt.space, nt.local = sp, loc
	}
	return nt, nil
}

// splitName resolves a QName in a name test. Unprefixed names are in no
// namespace (XSLT without xpath-default-namespace).
func (p *parser) splitName(qn string, _ bool) (string, string, error) {
	prefix, local, ok := strings.Cut(qn, ":")
	if !ok {
		return "", qn, nil
	}
	uri, err := p.resolvePrefix(prefix)
	return uri, local, err
}

func (p *parser) parsePrimary() (expr, error) {
	t := p.next()
	switch t.kind {
	case tString:
		return &literal{v: str(t.val)}, nil
	case tInteger:
		d, ok := ParseDecimal(t.val)
		if !ok {
			return nil, p.errorf("bad integer %q", t.val)
		}
		return &literal{v: Atomic{T: TInteger, D: d}}, nil
	case tDecimal:
		d, ok := ParseDecimal(t.val)
		if !ok {
			return nil, p.errorf("bad decimal %q", t.val)
		}
		return &literal{v: decimal(d)}, nil
	case tDouble:
		f, ok := parseDouble(t.val)
		if !ok {
			return nil, p.errorf("bad double %q", t.val)
		}
		return &literal{v: double(f)}, nil
	case tVar:
		return &varRef{name: p.varName(t.val)}, nil
	case tSym:
		switch t.val {
		case ".":
			return &contextItem{}, nil
		case "(":
			if p.isSym(")") {
				p.next()
				return &seqExpr{}, nil
			}
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			return &parenExpr{e: e}, p.expectSym(")")
		}
	case tName:
		if p.isSym("(") {
			return p.parseFunctionCall(t.val)
		}
	}
	p.i--
	return nil, p.errorf("unexpected %s", t)
}

func (p *parser) parseFunctionCall(name string) (expr, error) {
	p.next() // (
	var args []expr
	if !p.isSym(")") {
		for {
			a, err := p.parseExprSingle()
			if err != nil {
				return nil, err
			}
			args = append(args, a)
			if !p.isSym(",") {
				break
			}
			p.next()
		}
	}
	if err := p.expectSym(")"); err != nil {
		return nil, err
	}

	prefix, local, hasPrefix := strings.Cut(name, ":")
	uri := nsFN
	if hasPrefix {
		u, err := p.resolvePrefix(prefix)
		if err != nil {
			return nil, err
		}
		uri = u
	} else {
		local = name
	}

	if uri == nsXS {
		t, ok := xsTypes[local]
		if !ok || len(args) != 1 {
			return nil, p.errorf("unsupported constructor function %s#%d", name, len(args))
		}
		return &castExpr{e: args[0], t: t, optional: true}, nil
	}
	if uri != nsFN {
		if p.sc != nil && p.sc.Functions != nil {
			if fn, ok := p.sc.Functions(uri, local, len(args)); ok {
				return &userCall{name: name, fn: fn, args: args}, nil
			}
		}
		return nil, p.errorf("unknown function %s#%d", name, len(args))
	}
	if (local == "document" || local == "doc") && p.sc != nil && p.sc.BaseURI != "" {
		if fd := functions[local]; len(args) >= fd.min && (fd.max < 0 || len(args) <= fd.max) {
			return &docCall{base: p.sc.BaseURI, args: args}, nil
		}
	}
	fd, ok := functions[local]
	if !ok && p.sc != nil && p.sc.Functions != nil {
		// XSLT functions in the fn namespace (system-property, …)
		if fn, ok := p.sc.Functions(nsFN, local, len(args)); ok {
			return &userCall{name: local, fn: fn, args: args}, nil
		}
	}
	if !ok {
		return nil, p.errorf("unsupported function %s()", local)
	}
	if len(args) < fd.min || (fd.max >= 0 && len(args) > fd.max) {
		return nil, p.errorf("wrong number of arguments for %s(): %d", local, len(args))
	}
	return &funcCall{name: local, fn: fd, args: args}, nil
}
