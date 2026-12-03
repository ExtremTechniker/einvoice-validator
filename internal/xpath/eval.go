package xpath

import (
	"math"
	"slices"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

// Vars resolves variables that are not bound inside the expression.
type Vars interface {
	Lookup(name string) (Sequence, bool, error)
}

// MapVars is a fixed set of variables.
type MapVars map[string]Sequence

func (m MapVars) Lookup(name string) (Sequence, bool, error) {
	s, ok := m[name]
	return s, ok, nil
}

// Env is the dynamic environment of an evaluation.
type Env struct {
	Vars Vars
	// Document loads fn:document / fn:doc targets.
	Document func(uri string) (*xmltree.Document, error)
}

type scope struct {
	name   string
	value  Sequence
	parent *scope
}

type ctx struct {
	item      Item
	pos, size int
	vars      *scope
	env       *Env
	current   Item
}

func (c *ctx) with(item Item, pos, size int) *ctx {
	n := *c
	n.item, n.pos, n.size = item, pos, size
	return &n
}

func (c *ctx) bind(name string, v Sequence) *ctx {
	n := *c
	n.vars = &scope{name: name, value: v, parent: c.vars}
	return &n
}

// Evaluate evaluates e with item as context item.
func (e *Expr) Evaluate(item Item, env *Env) (Sequence, error) {
	if env == nil {
		env = &Env{}
	}
	c := &ctx{item: item, pos: 1, size: 1, env: env, current: item}
	return e.root.eval(c)
}

// EvaluateBool evaluates e and returns its effective boolean value.
func (e *Expr) EvaluateBool(item Item, env *Env) (bool, error) {
	s, err := e.Evaluate(item, env)
	if err != nil {
		return false, err
	}
	return ebv(s)
}

// EvaluateString evaluates e and joins the string values with spaces (xsl:value-of).
func (e *Expr) EvaluateString(item Item, env *Env) (string, error) {
	s, err := e.Evaluate(item, env)
	if err != nil {
		return "", err
	}
	out := ""
	for i, it := range s {
		if i > 0 {
			out += " "
		}
		out += stringValue(it)
	}
	return out, nil
}

// EBV is the effective boolean value of a sequence.
func EBV(s Sequence) (bool, error) { return ebv(s) }

type expr interface {
	eval(c *ctx) (Sequence, error)
}

type literal struct{ v Atomic }

func (l *literal) eval(*ctx) (Sequence, error) { return Sequence{l.v}, nil }

type varRef struct{ name string }

func (v *varRef) eval(c *ctx) (Sequence, error) {
	for s := c.vars; s != nil; s = s.parent {
		if s.name == v.name {
			return s.value, nil
		}
	}
	if c.env.Vars != nil {
		s, ok, err := c.env.Vars.Lookup(v.name)
		if err != nil {
			return nil, err
		}
		if ok {
			return s, nil
		}
	}
	return nil, errorf("XPST0008", "Variable $%s has not been declared", v.name)
}

type contextItem struct{}

func (contextItem) eval(c *ctx) (Sequence, error) {
	if c.item == nil {
		return nil, errorf("XPDY0002", "The context item is absent")
	}
	return Sequence{c.item}, nil
}

type parenExpr struct{ e expr }

func (p *parenExpr) eval(c *ctx) (Sequence, error) { return p.e.eval(c) }

type seqExpr struct{ items []expr }

func (s *seqExpr) eval(c *ctx) (Sequence, error) {
	var out Sequence
	for _, e := range s.items {
		v, err := e.eval(c)
		if err != nil {
			return nil, err
		}
		out = append(out, v...)
	}
	return out, nil
}

type binding struct {
	name string
	in   expr
}

type forExpr struct {
	bindings []binding
	ret      expr
}

func (f *forExpr) eval(c *ctx) (Sequence, error) {
	var out Sequence
	var loop func(c *ctx, i int) error
	loop = func(c *ctx, i int) error {
		if i == len(f.bindings) {
			v, err := f.ret.eval(c)
			out = append(out, v...)
			return err
		}
		in, err := f.bindings[i].in.eval(c)
		if err != nil {
			return err
		}
		for _, it := range in {
			if err := loop(c.bind(f.bindings[i].name, Sequence{it}), i+1); err != nil {
				return err
			}
		}
		return nil
	}
	return out, loop(c, 0)
}

type quantExpr struct {
	every    bool
	bindings []binding
	sat      expr
}

func (q *quantExpr) eval(c *ctx) (Sequence, error) {
	// returns true as soon as the outcome is decided
	var loop func(c *ctx, i int) (bool, error)
	loop = func(c *ctx, i int) (bool, error) {
		if i == len(q.bindings) {
			v, err := q.sat.eval(c)
			if err != nil {
				return false, err
			}
			b, err := ebv(v)
			if err != nil {
				return false, err
			}
			return b != q.every, nil
		}
		in, err := q.bindings[i].in.eval(c)
		if err != nil {
			return false, err
		}
		for _, it := range in {
			done, err := loop(c.bind(q.bindings[i].name, Sequence{it}), i+1)
			if err != nil || done {
				return done, err
			}
		}
		return false, nil
	}
	decided, err := loop(c, 0)
	if err != nil {
		return nil, err
	}
	// some: decided = found a true; every: decided = found a false
	return boolSeq(decided != q.every), nil
}

type ifExpr struct{ cond, then, els expr }

func (e *ifExpr) eval(c *ctx) (Sequence, error) {
	v, err := e.cond.eval(c)
	if err != nil {
		return nil, err
	}
	b, err := ebv(v)
	if err != nil {
		return nil, err
	}
	if b {
		return e.then.eval(c)
	}
	return e.els.eval(c)
}

type orExpr struct{ l, r expr }

func (e *orExpr) eval(c *ctx) (Sequence, error) {
	b, err := evalBool(e.l, c)
	if err != nil || b {
		return boolSeq(b), err
	}
	b, err = evalBool(e.r, c)
	return boolSeq(b), err
}

type andExpr struct{ l, r expr }

func (e *andExpr) eval(c *ctx) (Sequence, error) {
	b, err := evalBool(e.l, c)
	if err != nil || !b {
		return boolSeq(false), err
	}
	b, err = evalBool(e.r, c)
	return boolSeq(b), err
}

func evalBool(e expr, c *ctx) (bool, error) {
	v, err := e.eval(c)
	if err != nil {
		return false, err
	}
	return ebv(v)
}

type generalComp struct {
	op   string
	l, r expr
}

func (g *generalComp) eval(c *ctx) (Sequence, error) {
	lv, err := g.l.eval(c)
	if err != nil {
		return nil, err
	}
	rv, err := g.r.eval(c)
	if err != nil {
		return nil, err
	}
	la, ra := atomize(lv), atomize(rv)
	for _, x := range la {
		for _, y := range ra {
			ok, err := generalCompare(g.op, x.(Atomic), y.(Atomic))
			if err != nil {
				return nil, err
			}
			if ok {
				return boolSeq(true), nil
			}
		}
	}
	return boolSeq(false), nil
}

// generalCompare applies the general comparison rules for untyped values.
func generalCompare(op string, a, b Atomic) (bool, error) {
	var err error
	switch {
	case a.T == TUntyped && b.T == TUntyped:
		a, b = str(a.S), str(b.S)
	case a.T == TUntyped && b.T.numeric():
		a, err = cast(a, TDouble)
	case b.T == TUntyped && a.T.numeric():
		b, err = cast(b, TDouble)
	case a.T == TUntyped:
		if b.T.stringLike() {
			a = str(a.S)
		} else {
			a, err = cast(a, b.T)
		}
	case b.T == TUntyped:
		if a.T.stringLike() {
			b = str(b.S)
		} else {
			b, err = cast(b, a.T)
		}
	}
	if err != nil {
		return false, err
	}
	return compareOp(op, a, b)
}

func compareOp(op string, a, b Atomic) (bool, error) {
	cmp, err := compareAtomic(a, b)
	if err != nil {
		return false, err
	}
	if cmp == 2 { // NaN
		return op == "!=", nil
	}
	switch op {
	case "=":
		return cmp == 0, nil
	case "!=":
		return cmp != 0, nil
	case "<":
		return cmp < 0, nil
	case "<=":
		return cmp <= 0, nil
	case ">":
		return cmp > 0, nil
	case ">=":
		return cmp >= 0, nil
	}
	return false, errorf("XPST0003", "unknown operator %s", op)
}

type valueComp struct {
	op   string
	l, r expr
}

func (v *valueComp) eval(c *ctx) (Sequence, error) {
	a, ok, err := evalAtomicOpt(v.l, c, "first operand of '"+v.op+"'")
	if err != nil || !ok {
		return nil, err
	}
	b, ok, err := evalAtomicOpt(v.r, c, "second operand of '"+v.op+"'")
	if err != nil || !ok {
		return nil, err
	}
	if a.T == TUntyped {
		a = str(a.S)
	}
	if b.T == TUntyped {
		b = str(b.S)
	}
	r, err := compareOp(v.op, a, b)
	return boolSeq(r), err
}

func evalAtomicOpt(e expr, c *ctx, what string) (Atomic, bool, error) {
	s, err := e.eval(c)
	if err != nil {
		return Atomic{}, false, err
	}
	return atomizeOpt(s, what)
}

type nodeComp struct {
	op   string
	l, r expr
}

func (n *nodeComp) eval(c *ctx) (Sequence, error) {
	a, err := evalNodeOpt(n.l, c)
	if err != nil {
		return nil, err
	}
	b, err := evalNodeOpt(n.r, c)
	if err != nil || a == nil || b == nil {
		return nil, err
	}
	switch n.op {
	case "is":
		return boolSeq(a == b), nil
	case "<<":
		return boolSeq(xmltree.Before(a, b)), nil
	default:
		return boolSeq(xmltree.Before(b, a)), nil
	}
}

func evalNodeOpt(e expr, c *ctx) (*xmltree.Node, error) {
	s, err := e.eval(c)
	if err != nil {
		return nil, err
	}
	switch len(s) {
	case 0:
		return nil, nil
	case 1:
		if n, ok := s[0].(*xmltree.Node); ok {
			return n, nil
		}
	}
	return nil, errorf("XPTY0004", "Operand of a node comparison must be a single node")
}

type rangeExpr struct{ l, r expr }

func (r *rangeExpr) eval(c *ctx) (Sequence, error) {
	a, ok, err := evalAtomicOpt(r.l, c, "operand of 'to'")
	if err != nil || !ok {
		return nil, err
	}
	b, ok, err := evalAtomicOpt(r.r, c, "operand of 'to'")
	if err != nil || !ok {
		return nil, err
	}
	if a, err = cast(a, TInteger); err != nil {
		return nil, err
	}
	if b, err = cast(b, TInteger); err != nil {
		return nil, err
	}
	from, to := a.D.u.Int64(), b.D.u.Int64()
	if to-from > 10_000_000 {
		return nil, errorf("XPDY0130", "range too large")
	}
	var out Sequence
	for i := from; i <= to; i++ {
		out = append(out, integer(i))
	}
	return out, nil
}

type arithExpr struct {
	op   string
	l, r expr
}

func (e *arithExpr) eval(c *ctx) (Sequence, error) {
	a, ok, err := evalAtomicOpt(e.l, c, "first operand of '"+e.op+"'")
	if err != nil || !ok {
		return nil, err
	}
	b, ok, err := evalAtomicOpt(e.r, c, "second operand of '"+e.op+"'")
	if err != nil || !ok {
		return nil, err
	}
	r, err := arithmetic(e.op, a, b)
	if err != nil {
		return nil, err
	}
	return Sequence{r}, nil
}

func toNumeric(a Atomic) (Atomic, error) {
	if a.T == TUntyped {
		return cast(a, TDouble)
	}
	if !a.T.numeric() {
		return Atomic{}, errorf("XPTY0004", "Arithmetic operator is not defined for %s", a.T)
	}
	return a, nil
}

func arithmetic(op string, a, b Atomic) (Atomic, error) {
	var err error
	if a, err = toNumeric(a); err != nil {
		return Atomic{}, err
	}
	if b, err = toNumeric(b); err != nil {
		return Atomic{}, err
	}
	x, y := numericPromote(a, b)
	if x.T == TDouble {
		var f float64
		switch op {
		case "+":
			f = x.F + y.F
		case "-":
			f = x.F - y.F
		case "*":
			f = x.F * y.F
		case "div":
			f = x.F / y.F
		case "mod":
			f = math.Mod(x.F, y.F)
		case "idiv":
			if y.F == 0 {
				return Atomic{}, errorf("FOAR0001", "Integer division by zero")
			}
			q := math.Trunc(x.F / y.F)
			if math.IsNaN(q) || math.IsInf(q, 0) {
				return Atomic{}, errorf("FOAR0002", "Numeric operation overflow/underflow")
			}
			d, _ := decFromFloat(q)
			return Atomic{T: TInteger, D: d}, nil
		}
		return double(f), nil
	}
	var d Decimal
	ok := true
	switch op {
	case "+":
		d = x.D.Add(y.D)
	case "-":
		d = x.D.Sub(y.D)
	case "*":
		d = x.D.Mul(y.D)
	case "div":
		d, ok = x.D.Div(y.D)
		if ok {
			return decimal(d), nil
		}
	case "idiv":
		d, ok = x.D.IDiv(y.D)
		if ok {
			return Atomic{T: TInteger, D: d}, nil
		}
	case "mod":
		d, ok = x.D.Mod(y.D)
	}
	if !ok {
		return Atomic{}, errorf("FOAR0001", "Decimal divide by zero")
	}
	return Atomic{T: x.T, D: d}, nil
}

type unaryExpr struct {
	neg bool
	e   expr
}

func (u *unaryExpr) eval(c *ctx) (Sequence, error) {
	a, ok, err := evalAtomicOpt(u.e, c, "operand of unary minus")
	if err != nil || !ok {
		return nil, err
	}
	if a, err = toNumeric(a); err != nil {
		return nil, err
	}
	if !u.neg {
		return Sequence{a}, nil
	}
	if a.T == TDouble {
		return Sequence{double(-a.F)}, nil
	}
	return Sequence{Atomic{T: a.T, D: a.D.Neg()}}, nil
}

type castExpr struct {
	e        expr
	t        AType
	optional bool
	castable bool
}

func (ce *castExpr) eval(c *ctx) (Sequence, error) {
	s, err := ce.e.eval(c)
	if err != nil {
		return nil, err
	}
	a, ok, err := atomizeOpt(s, "the operand of a cast")
	if err != nil {
		if ce.castable {
			return boolSeq(false), nil
		}
		return nil, err
	}
	if !ok {
		if ce.castable {
			return boolSeq(ce.optional), nil
		}
		if ce.optional {
			return nil, nil
		}
		return nil, errorf("XPTY0004", "An empty sequence is not allowed as the operand of a cast to %s", ce.t)
	}
	r, err := cast(a, ce.t)
	if ce.castable {
		return boolSeq(err == nil), nil
	}
	if err != nil {
		return nil, err
	}
	return Sequence{r}, nil
}

type setExpr struct {
	op   string
	l, r expr
}

func (s *setExpr) eval(c *ctx) (Sequence, error) {
	lv, err := s.l.eval(c)
	if err != nil {
		return nil, err
	}
	rv, err := s.r.eval(c)
	if err != nil {
		return nil, err
	}
	ln, err := nodesOf(lv, s.op)
	if err != nil {
		return nil, err
	}
	rn, err := nodesOf(rv, s.op)
	if err != nil {
		return nil, err
	}
	switch s.op {
	case "union":
		return toSeq(sortNodes(append(ln, rn...))), nil
	default:
		in := map[*xmltree.Node]bool{}
		for _, n := range rn {
			in[n] = true
		}
		var out []*xmltree.Node
		for _, n := range ln {
			if in[n] == (s.op == "intersect") {
				out = append(out, n)
			}
		}
		return toSeq(sortNodes(out)), nil
	}
}

func nodesOf(s Sequence, op string) ([]*xmltree.Node, error) {
	out := make([]*xmltree.Node, 0, len(s))
	for _, it := range s {
		n, ok := it.(*xmltree.Node)
		if !ok {
			return nil, errorf("XPTY0004", "Operand of '%s' must be a sequence of nodes", op)
		}
		out = append(out, n)
	}
	return out, nil
}

func toSeq(ns []*xmltree.Node) Sequence {
	out := make(Sequence, len(ns))
	for i, n := range ns {
		out[i] = n
	}
	return out
}

// sortNodes sorts into document order and removes duplicates.
func sortNodes(ns []*xmltree.Node) []*xmltree.Node {
	if len(ns) < 2 {
		return ns
	}
	slices.SortFunc(ns, func(a, b *xmltree.Node) int {
		switch {
		case a == b:
			return 0
		case xmltree.Before(a, b):
			return -1
		}
		return 1
	})
	return slices.Compact(ns)
}

type rootExpr struct{}

func (rootExpr) eval(c *ctx) (Sequence, error) {
	n, ok := c.item.(*xmltree.Node)
	if !ok {
		return nil, errorf("XPDY0050", "The context item for '/' is not a node")
	}
	r := n.Root()
	if r.Kind != xmltree.DocumentNode {
		return nil, errorf("XPDY0050", "The root of the tree containing the context item is not a document node")
	}
	return Sequence{r}, nil
}

type pathExpr struct{ l, r expr }

func (p *pathExpr) eval(c *ctx) (Sequence, error) {
	lv, err := p.l.eval(c)
	if err != nil {
		return nil, err
	}
	if len(lv) == 0 {
		return nil, nil
	}
	var nodes []*xmltree.Node
	var atoms Sequence
	for i, it := range lv {
		n, ok := it.(*xmltree.Node)
		if !ok {
			return nil, errorf("XPTY0019", "The required type of the first operand of '/' is node(), supplied value %s is an atomic value", describe(it))
		}
		rv, err := p.r.eval(c.with(n, i+1, len(lv)))
		if err != nil {
			return nil, err
		}
		for _, r := range rv {
			if rn, ok := r.(*xmltree.Node); ok {
				nodes = append(nodes, rn)
			} else {
				atoms = append(atoms, r)
			}
		}
	}
	if len(nodes) > 0 && len(atoms) > 0 {
		return nil, errorf("XPTY0018", "Cannot mix nodes and atomic values in the result of a path expression")
	}
	if len(atoms) > 0 {
		return atoms, nil
	}
	if len(lv) > 1 {
		nodes = sortNodes(nodes)
	}
	return toSeq(nodes), nil
}

type filterExpr struct {
	primary expr
	preds   []expr
}

func (f *filterExpr) eval(c *ctx) (Sequence, error) {
	s, err := f.primary.eval(c)
	if err != nil {
		return nil, err
	}
	for _, p := range f.preds {
		if s, err = applyPredicate(c, s, p); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// applyPredicate filters s; positions are positions within s.
func applyPredicate(c *ctx, s Sequence, pred expr) (Sequence, error) {
	if lit, ok := pred.(*literal); ok && lit.v.T.numeric() {
		pos, ok := literalPosition(lit.v)
		if !ok || pos < 1 || pos > len(s) {
			return nil, nil
		}
		return Sequence{s[pos-1]}, nil
	}
	var out Sequence
	for i, it := range s {
		v, err := pred.eval(c.with(it, i+1, len(s)))
		if err != nil {
			return nil, err
		}
		keep, err := predicateTruth(v, i+1)
		if err != nil {
			return nil, err
		}
		if keep {
			out = append(out, it)
		}
	}
	return out, nil
}

func literalPosition(a Atomic) (int, bool) {
	switch a.T {
	case TInteger, TDecimal:
		if !a.D.IsInteger() {
			return 0, false
		}
		return int(a.D.norm().u.Int64()), true
	case TDouble:
		if a.F != math.Trunc(a.F) {
			return 0, false
		}
		return int(a.F), true
	}
	return 0, false
}

func predicateTruth(v Sequence, pos int) (bool, error) {
	if len(v) == 1 {
		if a, ok := v[0].(Atomic); ok && a.T.numeric() {
			p, ok := literalPosition(a)
			return ok && p == pos, nil
		}
	}
	return ebv(v)
}

// EvaluateStringItem returns fn:string of an item.
func EvaluateStringItem(it Item) (string, bool) {
	switch it.(type) {
	case Atomic, *xmltree.Node:
		return stringValue(it), true
	}
	return "", false
}
