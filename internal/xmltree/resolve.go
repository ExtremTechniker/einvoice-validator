package xmltree

import (
	"strconv"
	"strings"
)

// Resolve finds the element a location path points to, as validators report
// them: Schematron in its path styles (/*:a[namespace-uri()='…'][1],
// /p:a/p:b[2], /p:a[1]/p:b[1]) or as EQNames (/Q{uri}a[1]). It walks as far
// as the steps match and returns the deepest element reached, so a location
// ending in an attribute or text() gives its element. nil if not even the
// document element matches.
func (d *Document) Resolve(location string) *Node {
	if d == nil || d.Root == nil || !strings.HasPrefix(location, "/") {
		return nil
	}
	cur := d.Root
	var found *Node
	for _, step := range locationSteps(location) {
		s, ok := parseStep(step)
		if !ok {
			break
		}
		next := s.match(cur)
		if next == nil {
			break
		}
		cur, found = next, next
	}
	return found
}

// locationSteps splits a path at '/' outside brackets, braces and quotes.
func locationSteps(p string) []string {
	var out []string
	depth := 0
	var quote byte
	start := 1
	for i := 1; i < len(p); i++ {
		c := p[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '[' || c == '{':
			depth++
		case c == ']' || c == '}':
			depth--
		case c == '/' && depth == 0:
			out = append(out, p[start:i])
			start = i + 1
		}
	}
	return append(out, p[start:])
}

type locStep struct {
	space, local string // expanded name, if byURI
	lexical      string // prefix:local as written, if !byURI
	byURI        bool
	pos          int
}

func parseStep(s string) (locStep, bool) {
	var st locStep
	if s == "" || s[0] == '@' {
		return st, false
	}
	// name part, then predicates
	var name, preds string
	if strings.HasPrefix(s, "Q{") {
		end := strings.IndexByte(s, '}')
		if end < 0 {
			return st, false
		}
		rest := s[end+1:]
		local, p := splitPreds(rest)
		st.byURI, st.space, st.local, preds = true, s[2:end], local, p
	} else {
		name, preds = splitPreds(s)
		if strings.HasPrefix(name, "*:") {
			st.byURI, st.local = true, name[2:]
		} else {
			st.lexical = name
		}
	}
	st.pos = 1
	for preds != "" {
		if preds[0] != '[' {
			return st, false
		}
		end := closing(preds)
		if end < 0 {
			return st, false
		}
		in := preds[1:end]
		preds = preds[end+1:]
		if n, err := strconv.Atoi(in); err == nil {
			st.pos = n
			continue
		}
		const nsPred = "namespace-uri()="
		if strings.HasPrefix(in, nsPred) && len(in) >= len(nsPred)+2 {
			st.space = in[len(nsPred)+1 : len(in)-1]
			continue
		}
		return st, false
	}
	if st.local == "" && st.lexical == "" || st.local == "*" || strings.HasSuffix(st.local+st.lexical, ")") {
		return st, false
	}
	return st, true
}

func splitPreds(s string) (name, preds string) {
	if i := strings.IndexByte(s, '['); i >= 0 {
		return s[:i], s[i:]
	}
	return s, ""
}

// closing returns the index of the bracket closing p[0], quotes aware.
func closing(p string) int {
	depth := 0
	var quote byte
	for i := 0; i < len(p); i++ {
		c := p[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '[':
			depth++
		case c == ']':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func (s locStep) match(parent *Node) *Node {
	k := 0
	for _, c := range parent.Children {
		if c.Kind != ElementNode {
			continue
		}
		if s.byURI {
			if c.Local != s.local || c.Space != s.space {
				continue
			}
		} else if c.Name() != s.lexical {
			continue
		}
		k++
		if k == s.pos {
			return c
		}
	}
	return nil
}
