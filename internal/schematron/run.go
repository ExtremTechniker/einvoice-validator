package schematron

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
	"github.com/ExtremTechniker/einvoice-validator/internal/xpath"
)

// EvalError is a dynamic error raised while running the rules. Like an XSLT
// processor, the run stops at the first one.
type EvalError struct {
	ID       string
	Context  string
	Location string
	Expr     string
	Err      error
}

func (e *EvalError) Error() string {
	where := e.Location
	if where == "" {
		where = e.Context
	}
	id := ""
	if e.ID != "" {
		id = " " + e.ID
	}
	return fmt.Sprintf("schematron%s at %s: %v (in %q)", id, where, e.Err, abbreviate(e.Expr))
}

func (e *EvalError) Unwrap() error { return e.Err }

func abbreviate(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 160 {
		return s[:160] + "…"
	}
	return s
}

// globalVars evaluates the stylesheet's global variables lazily for one document.
type globalVars struct {
	s      *Schema
	doc    *xmltree.Document
	env    *xpath.Env
	values map[string]xpath.Sequence
	busy   map[string]bool
}

func (g *globalVars) Lookup(name string) (xpath.Sequence, bool, error) {
	if v, ok := g.values[name]; ok {
		return v, true, nil
	}
	for _, gl := range g.s.globals {
		if gl.name != name {
			continue
		}
		if g.busy[name] {
			return nil, false, fmt.Errorf("circular definition of global variable $%s", name)
		}
		g.busy[name] = true
		defer delete(g.busy, name)
		var v xpath.Sequence
		if gl.expr != nil {
			var err error
			if v, err = gl.expr.Evaluate(g.doc.Root, g.env); err != nil {
				return nil, false, err
			}
		} else {
			txt, err := renderText(gl.text, g.doc.Root, g.env)
			if err != nil {
				return nil, false, err
			}
			v = xpath.Sequence{xpath.Atomic{T: xpath.TUntyped, S: txt}}
		}
		g.values[name] = v
		return v, true, nil
	}
	return nil, false, nil
}

// letVars layers rule variables over the globals.
type letVars struct {
	name   string
	value  xpath.Sequence
	parent xpath.Vars
}

func (l *letVars) Lookup(name string) (xpath.Sequence, bool, error) {
	for v := l; v != nil; {
		if v.name == name {
			return v.value, true, nil
		}
		p, ok := v.parent.(*letVars)
		if !ok {
			return v.parent.Lookup(name)
		}
		v = p
	}
	return nil, false, nil
}

func renderText(parts []textPart, node *xmltree.Node, env *xpath.Env) (string, error) {
	var b strings.Builder
	for _, p := range parts {
		if p.expr == nil {
			b.WriteString(p.lit)
			continue
		}
		s, err := p.expr.EvaluateString(node, env)
		if err != nil {
			return "", err
		}
		b.WriteString(s)
	}
	return b.String(), nil
}

// Run validates doc and returns the findings in the order an XSLT processor
// would emit them (pattern by pattern, document order within a pattern).
func (s *Schema) Run(doc *xmltree.Document) ([]Finding, error) {
	env := &xpath.Env{Document: s.document}
	gv := &globalVars{s: s, doc: doc, env: env, values: map[string]xpath.Sequence{}, busy: map[string]bool{}}
	env.Vars = gv

	var findings []Finding
	for _, p := range s.patterns {
		claimed := map[*xmltree.Node]*rule{}
		var nodes []*xmltree.Node
		for _, r := range p.rules {
			seq, err := r.match.Evaluate(doc.Root, env)
			if err != nil {
				return nil, &EvalError{Context: r.context, Expr: r.context, Err: err}
			}
			for _, it := range seq {
				n, ok := it.(*xmltree.Node)
				if !ok {
					continue
				}
				// apply-templates select="@*|*" only ever reaches these kinds
				if n.Kind != xmltree.ElementNode && n.Kind != xmltree.AttributeNode && n.Kind != xmltree.DocumentNode {
					continue
				}
				if _, done := claimed[n]; !done {
					claimed[n] = r
					nodes = append(nodes, n)
				}
			}
		}
		sortDocOrder(nodes)
		for _, n := range nodes {
			out, err := s.fire(claimed[n], n, env)
			if err != nil {
				return nil, err
			}
			findings = append(findings, out...)
		}
	}
	return findings, nil
}

func sortDocOrder(ns []*xmltree.Node) {
	// insertion-friendly: nodes come mostly sorted already
	for i := 1; i < len(ns); i++ {
		for j := i; j > 0 && xmltree.Before(ns[j], ns[j-1]); j-- {
			ns[j], ns[j-1] = ns[j-1], ns[j]
		}
	}
}

func (s *Schema) fire(r *rule, n *xmltree.Node, base *xpath.Env) ([]Finding, error) {
	env := *base
	var out []Finding
	for _, in := range r.body {
		if in.test == nil { // let
			var v xpath.Sequence
			var err error
			if in.letExpr != nil {
				v, err = in.letExpr.Evaluate(n, &env)
			} else {
				var txt string
				txt, err = renderText(in.letText, n, &env)
				v = xpath.Sequence{xpath.Atomic{T: xpath.TUntyped, S: txt}}
			}
			if err != nil {
				return nil, s.evalError(r, n, "$"+in.letName, in.letExpr, err)
			}
			env.Vars = &letVars{name: in.letName, value: v, parent: env.Vars}
			continue
		}

		ok, err := in.test.EvaluateBool(n, &env)
		if err != nil {
			return nil, s.evalError(r, n, in.id, in.test, err)
		}
		if ok != in.report {
			continue
		}
		text, err := renderText(in.text, n, &env)
		if err != nil {
			return nil, s.evalError(r, n, in.id, in.test, err)
		}
		out = append(out, Finding{
			ID: in.id, Flag: in.flag, Role: in.role,
			Location: s.locate(n),
			Text:     text,
			Test:     in.test.Source(),
			Context:  r.context,
			Report:   in.report,
			Node:     n,
		})
	}
	return out, nil
}

func (s *Schema) evalError(r *rule, n *xmltree.Node, id string, e *xpath.Expr, err error) error {
	src := ""
	if e != nil {
		src = e.Source()
	}
	return &EvalError{ID: id, Context: r.context, Location: s.locate(n), Expr: src, Err: err}
}

// locate renders the svrl @location like the skeleton's path modes.
func (s *Schema) locate(n *xmltree.Node) string {
	switch n.Kind {
	case xmltree.AttributeNode:
		// The skeleton's location templates only match elements: XSLT's
		// built-in rule outputs the attribute's value.
		return n.Value
	case xmltree.DocumentNode:
		// built-in rule: process children, i.e. the document element
		if el := n.Doc.Element(); el != nil {
			return s.locate(el)
		}
		return ""
	case xmltree.ElementNode:
	default:
		return n.Value
	}

	var chain []*xmltree.Node
	for e := n; e != nil && e.Kind == xmltree.ElementNode; e = e.Parent {
		chain = append(chain, e)
	}
	var b strings.Builder
	for i := len(chain) - 1; i >= 0; i-- {
		e := chain[i]
		hasParentElement := e.Parent != nil && e.Parent.Kind == xmltree.ElementNode
		b.WriteByte('/')
		switch s.location {
		case locFullPath:
			if e.Space == "" {
				b.WriteString(e.Name())
			} else {
				b.WriteString("*:" + e.Local + "[namespace-uri()='" + e.Space + "']")
			}
			b.WriteString("[" + strconv.Itoa(1+precedingSameName(e, true)) + "]")
		case locFullPath2:
			b.WriteString(e.Name())
			if k := precedingSameName(e, false); k > 0 {
				b.WriteString("[" + strconv.Itoa(k+1) + "]")
			}
		case locFullPath3:
			b.WriteString(e.Name())
			if hasParentElement {
				b.WriteString("[" + strconv.Itoa(1+precedingSameName(e, false)) + "]")
			}
		}
	}
	return b.String()
}

// precedingSameName counts preceding sibling elements with the same name:
// expanded name (byURI) or lexical name.
func precedingSameName(e *xmltree.Node, byURI bool) int {
	if e.Parent == nil {
		return 0
	}
	k := 0
	for _, s := range e.Parent.Children {
		if s == e {
			break
		}
		if s.Kind != xmltree.ElementNode {
			continue
		}
		if byURI && s.Local == e.Local && s.Space == e.Space || !byURI && s.Name() == e.Name() {
			k++
		}
	}
	return k
}
