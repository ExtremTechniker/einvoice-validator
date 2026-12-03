package xpath

import (
	"slices"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

type axis uint8

const (
	axisChild axis = iota
	axisDescendant
	axisAttribute
	axisSelf
	axisDescendantOrSelf
	axisFollowingSibling
	axisFollowing
	axisParent
	axisAncestor
	axisPrecedingSibling
	axisPreceding
	axisAncestorOrSelf
)

func (a axis) reverse() bool {
	return a == axisParent || a == axisAncestor || a == axisPrecedingSibling || a == axisPreceding || a == axisAncestorOrSelf
}

type testKind uint8

const (
	testName testKind = iota
	testAnyNode
	testText
	testComment
	testPI
	testDocument
	testElement
	testAttribute
)

type nodeTest struct {
	kind     testKind
	space    string
	local    string
	anySpace bool
	anyLocal bool
	typed    bool // element(N, T) / attribute(N, T)
	never    bool // type annotation that untyped nodes never have
}

func (t *nodeTest) nameMatches(n *xmltree.Node) bool {
	return (t.anyLocal || n.Local == t.local) && (t.anySpace || n.Space == t.space)
}

func (t *nodeTest) matches(n *xmltree.Node, ax axis) bool {
	if t.never {
		return false
	}
	switch t.kind {
	case testAnyNode:
		return true
	case testText:
		return n.Kind == xmltree.TextNode
	case testComment:
		return n.Kind == xmltree.CommentNode
	case testPI:
		return n.Kind == xmltree.PINode && (t.local == "" || t.local == n.Local)
	case testDocument:
		return n.Kind == xmltree.DocumentNode
	case testElement:
		return n.Kind == xmltree.ElementNode && t.nameMatches(n)
	case testAttribute:
		return n.Kind == xmltree.AttributeNode && t.nameMatches(n)
	default: // name test: principal node kind of the axis
		if ax == axisAttribute {
			return n.Kind == xmltree.AttributeNode && t.nameMatches(n)
		}
		return n.Kind == xmltree.ElementNode && t.nameMatches(n)
	}
}

type stepExpr struct {
	axis  axis
	test  nodeTest
	preds []expr
}

// axisNodes appends the nodes of the axis in axis order (reverse axes: nearest first).
func axisNodes(n *xmltree.Node, ax axis, test *nodeTest, out []*xmltree.Node) []*xmltree.Node {
	add := func(m *xmltree.Node) {
		if test.matches(m, ax) {
			out = append(out, m)
		}
	}
	switch ax {
	case axisChild:
		for _, c := range n.Children {
			add(c)
		}
	case axisAttribute:
		for _, a := range n.Attrs {
			add(a)
		}
	case axisSelf:
		add(n)
	case axisDescendant, axisDescendantOrSelf:
		if ax == axisDescendantOrSelf {
			add(n)
		}
		var walk func(*xmltree.Node)
		walk = func(m *xmltree.Node) {
			for _, c := range m.Children {
				add(c)
				if len(c.Children) > 0 {
					walk(c)
				}
			}
		}
		walk(n)
	case axisParent:
		if n.Parent != nil {
			add(n.Parent)
		}
	case axisAncestor, axisAncestorOrSelf:
		if ax == axisAncestorOrSelf {
			add(n)
		}
		for p := n.Parent; p != nil; p = p.Parent {
			add(p)
		}
	case axisFollowingSibling, axisPrecedingSibling:
		if n.Parent == nil || n.Kind == xmltree.AttributeNode {
			break
		}
		sibs := n.Parent.Children
		i := slices.Index(sibs, n)
		if ax == axisFollowingSibling {
			for _, s := range sibs[i+1:] {
				add(s)
			}
		} else {
			for j := i - 1; j >= 0; j-- {
				add(sibs[j])
			}
		}
	case axisFollowing:
		start := n
		if n.Kind == xmltree.AttributeNode {
			start = n.Parent
			// descendants of the owner element follow the attribute
			out = axisNodes(start, axisDescendant, test, out)
		}
		for m := start; m != nil && m.Parent != nil; m = m.Parent {
			sibs := m.Parent.Children
			for _, s := range sibs[slices.Index(sibs, m)+1:] {
				out = axisNodes(s, axisDescendantOrSelf, test, out)
			}
		}
	case axisPreceding:
		start := n
		if n.Kind == xmltree.AttributeNode {
			start = n.Parent
		}
		var all []*xmltree.Node
		for m := start; m != nil && m.Parent != nil; m = m.Parent {
			sibs := m.Parent.Children
			for _, s := range sibs[:slices.Index(sibs, m)] {
				all = axisNodes(s, axisDescendantOrSelf, test, all)
			}
		}
		sortNodes(all)
		for j := len(all) - 1; j >= 0; j-- {
			out = append(out, all[j])
		}
	}
	return out
}

func (s *stepExpr) eval(c *ctx) (Sequence, error) {
	n, ok := c.item.(*xmltree.Node)
	if !ok {
		if c.item == nil {
			return nil, errorf("XPDY0002", "The context item for an axis step is absent")
		}
		return nil, errorf("XPTY0020", "The context item for an axis step is not a node")
	}
	nodes := axisNodes(n, s.axis, &s.test, nil)
	seq := toSeq(nodes)
	for _, p := range s.preds {
		var err error
		if seq, err = applyPredicate(c, seq, p); err != nil {
			return nil, err
		}
	}
	if s.axis.reverse() || s.axis == axisFollowing && n.Kind == xmltree.AttributeNode {
		ns, _ := nodesOf(seq, "/")
		return toSeq(sortNodes(ns)), nil
	}
	return seq, nil
}
