package xsd

import (
	"encoding/base64"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

const nsXSI = "http://www.w3.org/2001/XMLSchema-instance"

// maxErrors mirrors the KoSIT validator, which stops collecting at 50.
const maxErrors = 50

// Error is a validation error in Xerces wording.
type Error struct {
	Line, Col int
	Code      string // e.g. cvc-complex-type.2.4.a
	Msg       string
}

func (e Error) Error() string { return fmt.Sprintf("%d:%d %s: %s", e.Line, e.Col, e.Code, e.Msg) }

var (
	reDecimal = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)$`)
	reInteger = regexp.MustCompile(`^[+-]?\d+$`)
	reDate    = regexp.MustCompile(`^-?\d{4,}-(\d{2})-(\d{2})(Z|[+-]\d{2}:\d{2})?$`)
	reLang    = regexp.MustCompile(`^[a-zA-Z]{1,8}(-[a-zA-Z0-9]{1,8})*$`)
	reDouble  = regexp.MustCompile(`^([+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?|[+-]?INF|NaN)$`)
	reHex     = regexp.MustCompile(`^([0-9a-fA-F]{2})*$`)
	reNMToken = regexp.MustCompile(`^[\pL\pN._:\-]+$`)
)

// intRanges are the value spaces of the bounded integer types.
var intRanges = map[string][2]string{
	"long": {"-9223372036854775808", "9223372036854775807"}, "int": {"-2147483648", "2147483647"},
	"short": {"-32768", "32767"}, "byte": {"-128", "127"},
	"unsignedLong": {"0", "18446744073709551615"}, "unsignedInt": {"0", "4294967295"},
	"unsignedShort": {"0", "65535"}, "unsignedByte": {"0", "255"},
}

func builtinType(local string) (*simpleType, error) {
	ws := "collapse"
	switch local {
	case "string", "anySimpleType":
		ws = "preserve"
	case "normalizedString":
		ws = "replace"
	case "token", "decimal", "integer", "nonNegativeInteger", "positiveInteger", "nonPositiveInteger", "negativeInteger",
		"long", "int", "short", "byte", "unsignedLong", "unsignedInt", "unsignedShort", "unsignedByte",
		"boolean", "base64Binary", "hexBinary", "anyURI", "language", "double", "float",
		"NMTOKEN", "NMTOKENS", "Name", "NCName", "ID", "IDREF", "IDREFS", "ENTITY", "ENTITIES", "QName", "NOTATION",
		"date", "time", "dateTime", "duration", "gYear", "gYearMonth", "gMonth", "gMonthDay", "gDay":
	default:
		return nil, fmt.Errorf("built-in type xs:%s is not supported", local)
	}
	return &simpleType{name: local, builtin: local, whiteSpace: ws}, nil
}

var (
	reTZ         = `(Z|[+-]((0\d|1[0-3]):[0-5]\d|14:00))?`
	reTime       = regexp.MustCompile(`^(([01]\d|2[0-3]):[0-5]\d:[0-5]\d(\.\d+)?|24:00:00(\.0+)?)` + reTZ + `$`)
	reDateTime   = regexp.MustCompile(`^-?\d{4,}-(\d\d)-(\d\d)T(([01]\d|2[0-3]):[0-5]\d:[0-5]\d(\.\d+)?|24:00:00(\.0+)?)` + reTZ + `$`)
	reDuration   = regexp.MustCompile(`^-?P(\d+Y)?(\d+M)?(\d+D)?(T(\d+H)?(\d+M)?(\d+(\.\d+)?S)?)?$`)
	reGYear      = regexp.MustCompile(`^-?\d{4,}` + reTZ + `$`)
	reGYearMonth = regexp.MustCompile(`^-?\d{4,}-(0[1-9]|1[0-2])` + reTZ + `$`)
	reGMonth     = regexp.MustCompile(`^--(0[1-9]|1[0-2])` + reTZ + `$`)
	reGMonthDay  = regexp.MustCompile(`^--(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])` + reTZ + `$`)
	reGDay       = regexp.MustCompile(`^---(0[1-9]|[12]\d|3[01])` + reTZ + `$`)
	reNCName     = regexp.MustCompile(`^[\pL_][\pL\pN._\-]*$`)
	reName       = regexp.MustCompile(`^[\pL_:][\pL\pN._:\-]*$`)
	reQName      = regexp.MustCompile(`^([\pL_][\pL\pN._\-]*:)?[\pL_][\pL\pN._\-]*$`)
)

func normalizeWS(v, mode string) string {
	switch mode {
	case "replace":
		return strings.Map(func(r rune) rune {
			if r == '\t' || r == '\n' || r == '\r' {
				return ' '
			}
			return r
		}, v)
	case "collapse":
		return strings.Join(strings.FieldsFunc(v, func(r rune) bool {
			return r == ' ' || r == '\t' || r == '\n' || r == '\r'
		}), " ")
	}
	return v
}

// check validates a value; it returns Xerces-style errors (without position).
func (st *simpleType) check(raw string) []Error {
	v := normalizeWS(raw, st.whiteSpace)
	bad := func(code, format string, args ...any) []Error {
		return []Error{{Code: code, Msg: fmt.Sprintf(format, args...)}}
	}
	invalid := func() []Error {
		return bad("cvc-datatype-valid.1.2.1", "'%s' is not a valid value for '%s'.", v, st.builtin)
	}

	switch st.builtin {
	case "decimal":
		if !reDecimal.MatchString(v) {
			return invalid()
		}
	case "integer", "nonNegativeInteger", "positiveInteger", "nonPositiveInteger", "negativeInteger",
		"long", "int", "short", "byte", "unsignedLong", "unsignedInt", "unsignedShort", "unsignedByte":
		if !reInteger.MatchString(v) {
			return invalid()
		}
		n, _ := new(big.Int).SetString(strings.TrimPrefix(v, "+"), 10)
		switch st.builtin {
		case "nonNegativeInteger":
			if n.Sign() < 0 {
				return invalid()
			}
		case "positiveInteger":
			if n.Sign() <= 0 {
				return invalid()
			}
		case "nonPositiveInteger":
			if n.Sign() > 0 {
				return invalid()
			}
		case "negativeInteger":
			if n.Sign() >= 0 {
				return invalid()
			}
		}
		if r, ok := intRanges[st.builtin]; ok {
			lo, _ := new(big.Int).SetString(r[0], 10)
			hi, _ := new(big.Int).SetString(r[1], 10)
			if n.Cmp(lo) < 0 || n.Cmp(hi) > 0 {
				return invalid()
			}
		}
	case "time":
		if !reTime.MatchString(v) {
			return invalid()
		}
	case "dateTime":
		m := reDateTime.FindStringSubmatch(v)
		if m == nil || m[1] < "01" || m[1] > "12" || m[2] < "01" || m[2] > "31" {
			return invalid()
		}
	case "duration":
		if !reDuration.MatchString(v) || v == "P" || v == "-P" || strings.HasSuffix(v, "T") {
			return invalid()
		}
	case "gYear", "gYearMonth", "gMonth", "gMonthDay", "gDay":
		re := map[string]*regexp.Regexp{"gYear": reGYear, "gYearMonth": reGYearMonth, "gMonth": reGMonth, "gMonthDay": reGMonthDay, "gDay": reGDay}[st.builtin]
		if !re.MatchString(v) {
			return invalid()
		}
	case "NCName", "ID", "IDREF", "ENTITY":
		if !reNCName.MatchString(v) {
			return invalid()
		}
	case "Name":
		if !reName.MatchString(v) {
			return invalid()
		}
	case "QName", "NOTATION":
		if !reQName.MatchString(v) {
			return invalid()
		}
	case "IDREFS", "ENTITIES", "NMTOKENS":
		item := reNCName
		if st.builtin == "NMTOKENS" {
			item = reNMToken
		}
		parts := strings.Fields(v)
		if len(parts) == 0 {
			return invalid()
		}
		for _, p := range parts {
			if !item.MatchString(p) {
				return invalid()
			}
		}
	case "boolean":
		if v != "true" && v != "false" && v != "1" && v != "0" {
			return invalid()
		}
	case "base64Binary":
		compact := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\t' || r == '\n' || r == '\r' {
				return -1
			}
			return r
		}, v)
		if _, err := base64.StdEncoding.Strict().DecodeString(compact); err != nil {
			return invalid()
		}
	case "hexBinary":
		if !reHex.MatchString(v) {
			return invalid()
		}
	case "date":
		m := reDate.FindStringSubmatch(v)
		if m == nil || m[1] < "01" || m[1] > "12" || m[2] < "01" || m[2] > "31" {
			return invalid()
		}
	case "language":
		if !reLang.MatchString(v) {
			return invalid()
		}
	case "double", "float":
		if !reDouble.MatchString(v) {
			return invalid()
		}
	case "NMTOKEN":
		if !reNMToken.MatchString(v) {
			return invalid()
		}
	}

	length := utf8.RuneCountInString(v)
	if st.builtin == "base64Binary" || st.builtin == "hexBinary" {
		length = -1 // length facets count octets; not used by the shipped schemas
	}
	if st.length != nil && length >= 0 && length != *st.length {
		return bad("cvc-length-valid", "Value '%s' with length = '%d' is not facet-valid with respect to length '%d' for type '%s'.", v, length, *st.length, st.name)
	}
	if st.minLength != nil && length >= 0 && length < *st.minLength {
		return bad("cvc-minLength-valid", "Value '%s' with length = '%d' is not facet-valid with respect to minLength '%d' for type '%s'.", v, length, *st.minLength, st.name)
	}
	if st.maxLength != nil && length >= 0 && length > *st.maxLength {
		return bad("cvc-maxLength-valid", "Value '%s' with length = '%d' is not facet-valid with respect to maxLength '%d' for type '%s'.", v, length, *st.maxLength, st.name)
	}
	for _, group := range st.patterns {
		ok := false
		for _, re := range group {
			if re.MatchString(v) {
				ok = true
				break
			}
		}
		if !ok {
			return bad("cvc-pattern-valid", "Value '%s' is not facet-valid with respect to pattern '%s' for type '%s'.", v, strings.TrimSuffix(strings.TrimPrefix(group[0].String(), "^(?:"), ")$"), st.name)
		}
	}
	if len(st.enums) > 0 {
		found := false
		for _, e := range st.enums {
			if e == v {
				found = true
				break
			}
		}
		if !found {
			return bad("cvc-enumeration-valid", "Value '%s' is not facet-valid with respect to enumeration '[%s]'. It must be a value from the enumeration.", v, strings.Join(st.enums, ", "))
		}
	}
	if st.builtin == "decimal" || strings.HasSuffix(st.builtin, "nteger") {
		if errs := st.checkNumericFacets(v); errs != nil {
			return errs
		}
	}
	return nil
}

func ratOf(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(strings.TrimPrefix(s, "+"))
	if !ok {
		return nil
	}
	return r
}

func (st *simpleType) checkNumericFacets(v string) []Error {
	bad := func(code, facet, bound string) []Error {
		return []Error{{Code: code, Msg: fmt.Sprintf("Value '%s' is not facet-valid with respect to %s '%s' for type '%s'.", v, facet, bound, st.name)}}
	}
	val := ratOf(v)
	if val == nil {
		return nil
	}
	if st.minIncl != nil && val.Cmp(ratOf(*st.minIncl)) < 0 {
		return bad("cvc-minInclusive-valid", "minInclusive", *st.minIncl)
	}
	if st.maxIncl != nil && val.Cmp(ratOf(*st.maxIncl)) > 0 {
		return bad("cvc-maxInclusive-valid", "maxInclusive", *st.maxIncl)
	}
	if st.minExcl != nil && val.Cmp(ratOf(*st.minExcl)) <= 0 {
		return bad("cvc-minExclusive-valid", "minExclusive", *st.minExcl)
	}
	if st.maxExcl != nil && val.Cmp(ratOf(*st.maxExcl)) >= 0 {
		return bad("cvc-maxExclusive-valid", "maxExclusive", *st.maxExcl)
	}
	digits := strings.TrimLeft(strings.TrimLeft(v, "+-"), "0")
	intPart, frac, _ := strings.Cut(digits, ".")
	frac = strings.TrimRight(frac, "0")
	if st.fracDig != nil && len(frac) > *st.fracDig {
		return []Error{{Code: "cvc-fractionDigits-valid", Msg: fmt.Sprintf("Value '%s' has %d fraction digits, but the number of fraction digits has been limited to %d.", v, len(frac), *st.fracDig)}}
	}
	if total := len(intPart) + len(frac); st.totalDig != nil && total > *st.totalDig {
		return []Error{{Code: "cvc-totalDigits-valid", Msg: fmt.Sprintf("Value '%s' has %d total digits, but the number of total digits has been limited to %d.", v, total, *st.totalDig)}}
	}
	return nil
}

// --- content model automaton ------------------------------------------------

type nfaEdge struct {
	decl *elementDecl
	wild *wildcard
	to   int
}

type nfaState struct {
	eps   []int
	edges []nfaEdge
}

type nfa struct {
	states []nfaState
	start  int
	accept int
	decls  []*elementDecl // all element declarations of the model
}

func (n *nfa) add() int {
	n.states = append(n.states, nfaState{})
	return len(n.states) - 1
}

func (ct *complexType) compile() {
	if ct.nfa != nil || ct.content == nil {
		return
	}
	n := &nfa{}
	n.start = n.add()
	n.accept = n.build(ct.content, n.start)
	ct.nfa = n
}

func (n *nfa) build(p *particle, from int) int {
	once := func(from int) int {
		switch p.kind {
		case pElement:
			to := n.add()
			n.states[from].edges = append(n.states[from].edges, nfaEdge{decl: p.elem, to: to})
			n.decls = append(n.decls, p.elem)
			return to
		case pAny:
			to := n.add()
			n.states[from].edges = append(n.states[from].edges, nfaEdge{wild: p.wild, to: to})
			return to
		case pSequence:
			cur := from
			for _, c := range p.children {
				cur = n.build(c, cur)
			}
			return cur
		default: // choice
			end := n.add()
			for _, c := range p.children {
				e := n.build(c, from)
				n.states[e].eps = append(n.states[e].eps, end)
			}
			if len(p.children) == 0 {
				return from
			}
			return end
		}
	}

	cur := from
	for i := 0; i < p.min; i++ {
		cur = once(cur)
	}
	if p.max < 0 {
		loop := n.add()
		n.states[cur].eps = append(n.states[cur].eps, loop)
		e := once(loop)
		n.states[e].eps = append(n.states[e].eps, loop)
		return loop
	}
	for i := p.min; i < p.max; i++ {
		e := once(cur)
		next := n.add()
		n.states[cur].eps = append(n.states[cur].eps, next)
		n.states[e].eps = append(n.states[e].eps, next)
		cur = next
	}
	return cur
}

func (n *nfa) closure(set []int) []int {
	seen := make(map[int]bool, len(set))
	stack := append([]int{}, set...)
	var out []int
	for len(stack) > 0 {
		s := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
		stack = append(stack, n.states[s].eps...)
	}
	return out
}

// step consumes an element; it returns the matched declaration (or the
// wildcard that admits it) and the next states.
func (n *nfa) step(set []int, name qname) (*elementDecl, *wildcard, []int) {
	var decl *elementDecl
	var wild *wildcard
	var next []int
	for _, s := range set {
		for _, e := range n.states[s].edges {
			switch {
			case e.decl != nil && e.decl.name == name:
				if decl == nil {
					decl = e.decl
				}
				next = append(next, e.to)
			case e.wild != nil && e.wild.allows(name.space):
				if wild == nil {
					wild = e.wild
				}
				next = append(next, e.to)
			}
		}
	}
	if len(next) == 0 {
		return nil, nil, nil
	}
	if decl != nil {
		wild = nil
	}
	return decl, wild, n.closure(next)
}

// expected lists the element names allowed next, in model order.
func (n *nfa) expected(set []int) []string {
	type cand struct {
		state int
		name  string
	}
	var cs []cand
	seen := map[string]bool{}
	for _, s := range set {
		for _, e := range n.states[s].edges {
			var nm string
			if e.wild != nil {
				nm = e.wild.text
			} else {
				nm = e.decl.name.String()
			}
			if !seen[nm] {
				seen[nm] = true
				cs = append(cs, cand{s, nm})
			}
		}
	}
	// model order = order of state creation
	for i := 1; i < len(cs); i++ {
		for j := i; j > 0 && cs[j].state < cs[j-1].state; j-- {
			cs[j], cs[j-1] = cs[j-1], cs[j]
		}
	}
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.name
	}
	return out
}

func (n *nfa) accepts(set []int) bool {
	for _, s := range set {
		if s == n.accept {
			return true
		}
	}
	return false
}

func (n *nfa) declByName(name qname) *elementDecl {
	for _, d := range n.decls {
		if d.name == name {
			return d
		}
	}
	return nil
}

// --- validation ---------------------------------------------------------------

type validator struct {
	s    *Schema
	errs []Error
}

func (v *validator) report(n *xmltree.Node, code, format string, args ...any) {
	if len(v.errs) >= maxErrors {
		return
	}
	v.errs = append(v.errs, Error{Line: n.Line, Col: n.Col, Code: code, Msg: fmt.Sprintf(format, args...)})
}

func (v *validator) full() bool { return len(v.errs) >= maxErrors }

// end is a node standing for the position after n (its end tag / last
// character), where Xerces reports value and completeness errors.
func end(n *xmltree.Node) *xmltree.Node {
	if n.EndLine == 0 {
		return n
	}
	return &xmltree.Node{Line: n.EndLine, Col: n.EndCol}
}

// Validate checks doc against the schema. It returns nil for a valid document.
func (s *Schema) Validate(doc *xmltree.Document) []Error {
	v := &validator{s: s}
	root := doc.Element()
	decl := s.elements[qname{root.Space, root.Local}]
	if decl == nil {
		v.report(root, "cvc-elt.1.a", "Cannot find the declaration of element '%s'.", root.Name())
		return v.errs
	}
	v.element(root, decl)
	return v.errs
}

func (v *validator) element(el *xmltree.Node, decl *elementDecl) {
	if v.full() {
		return
	}
	nilled := false
	for _, a := range el.Attrs {
		if a.Space == nsXSI && a.Local == "type" {
			v.report(el, "cvc-elt.4.2", "xsi:type on element '%s' is not supported by this validator.", el.Name())
			return
		}
		if a.Space == nsXSI && a.Local == "nil" && normalizeWS(a.Value, "collapse") == "true" {
			nilled = true
		}
	}
	if decl.abstract {
		v.report(el, "cvc-elt.2", "The value of {abstract} in the element declaration for '%s' must be false.", el.Name())
		return
	}
	if nilled {
		if !decl.nillable {
			v.report(el, "cvc-elt.3.1", "Attribute 'http://www.w3.org/2001/XMLSchema-instance,nil' must not appear on element '%s', because the {nillable} property of '%s' is false.", el.Name(), el.Name())
			return
		}
		if len(el.ChildElements()) > 0 || strings.TrimSpace(el.StringValue()) != "" {
			v.report(el, "cvc-elt.3.2.1", "Element '%s' cannot have character or element information [children], because 'http://www.w3.org/2001/XMLSchema-instance,nil' is specified.", el.Name())
		}
		if ct, ok := decl.typ.(*complexType); ok {
			v.attributes(el, ct)
		}
		return
	}
	if decl.fixed != nil && len(el.ChildElements()) == 0 {
		if got := strings.TrimSpace(el.StringValue()); got != strings.TrimSpace(*decl.fixed) {
			v.report(end(el), "cvc-elt.5.2.2.2.2", "The value '%s' of element '%s' does not match the {value constraint} value '%s'.", got, el.Name(), *decl.fixed)
		}
	}
	switch t := decl.typ.(type) {
	case *simpleType:
		for _, a := range el.Attrs {
			if a.Space != nsXSI {
				v.report(el, "cvc-type.3.1.1", "Element '%s' is a simple type, so it cannot have attributes, excepting those whose namespace name is identical to 'http://www.w3.org/2001/XMLSchema-instance' and whose [local name] is one of 'type', 'nil', 'schemaLocation' or 'noNamespaceSchemaLocation'. However, the attribute, '%s' was found.", el.Name(), a.Name())
			}
		}
		if len(el.ChildElements()) > 0 {
			v.report(el, "cvc-type.3.1.2", "Element '%s' is a simple type, so it must have no element information item [children].", el.Name())
			return
		}
		value := el.StringValue()
		if errs := t.check(value); errs != nil {
			v.reportAll(end(el), errs)
			v.report(end(el), "cvc-type.3.1.3", "The value '%s' of element '%s' is not valid.", normalizeWS(value, t.whiteSpace), el.Name())
		}
	case *complexType:
		v.attributes(el, t)
		if t.simpleContent != nil {
			if len(el.ChildElements()) > 0 {
				v.report(el, "cvc-complex-type.2.2", "Element '%s' must have no element [children], and the value must be valid.", el.Name())
				return
			}
			if errs := t.simpleContent.check(el.StringValue()); errs != nil {
				v.reportAll(end(el), errs)
				v.report(end(el), "cvc-complex-type.2.2", "Element '%s' must have no element [children], and the value must be valid.", el.Name())
			}
			return
		}
		v.content(el, t)
	}
}

func (v *validator) reportAll(el *xmltree.Node, errs []Error) {
	for _, e := range errs {
		v.report(el, e.Code, "%s", e.Msg)
	}
}

func (v *validator) attributes(el *xmltree.Node, t *complexType) {
	for _, a := range el.Attrs {
		if a.Space == nsXSI {
			continue
		}
		var decl *attributeDecl
		for _, d := range t.attrs {
			if d.name == a.Local && d.space == a.Space && d.typ != prohibited {
				decl = d
				break
			}
		}
		if decl == nil && t.anyAttr != nil && t.anyAttr.allows(a.Space) {
			if t.anyAttr.process == "skip" {
				continue
			}
			g := v.s.attrs[qname{a.Space, a.Local}]
			if g == nil {
				if t.anyAttr.process == "strict" {
					v.report(el, "cvc-complex-type.3.2.2", "Attribute '%s' is not allowed to appear in element '%s'.", a.Name(), el.Name())
				}
				continue
			}
			decl = g
		}
		if decl == nil {
			v.report(el, "cvc-complex-type.3.2.2", "Attribute '%s' is not allowed to appear in element '%s'.", a.Name(), el.Name())
			continue
		}
		if errs := decl.typ.check(a.Value); errs != nil {
			v.reportAll(el, errs)
			v.report(el, "cvc-attribute.3", "The value '%s' of attribute '%s' on element '%s' is not valid with respect to its type, '%s'.", normalizeWS(a.Value, decl.typ.whiteSpace), a.Name(), el.Name(), decl.typ.name)
			continue
		}
		if decl.fixed != nil && normalizeWS(a.Value, decl.typ.whiteSpace) != normalizeWS(*decl.fixed, decl.typ.whiteSpace) {
			v.report(el, "cvc-attribute.4", "The value '%s' of attribute '%s' on element '%s' is not valid with respect to its fixed {value constraint}. The attribute must have a value of '%s'.", normalizeWS(a.Value, decl.typ.whiteSpace), a.Name(), el.Name(), *decl.fixed)
		}
	}
	for _, d := range t.attrs {
		if !d.required || d.typ == prohibited {
			continue
		}
		found := false
		for _, a := range el.Attrs {
			if a.Local == d.name && a.Space == d.space {
				found = true
				break
			}
		}
		if !found {
			v.report(el, "cvc-complex-type.4", "Attribute '%s' must appear on element '%s'.", d.name, el.Name())
		}
	}
}

func (v *validator) content(el *xmltree.Node, t *complexType) {
	for _, c := range el.Children {
		if t.mixed {
			break
		}
		if c.Kind == xmltree.TextNode && strings.TrimSpace(c.Value) != "" {
			code, why := "cvc-complex-type.2.3", "element-only"
			if t.nfa == nil {
				code, why = "cvc-complex-type.2.1", "empty"
			}
			if why == "empty" {
				v.report(end(el), code, "Element '%s' must have no character or element information item [children], because the type's content type is empty.", el.Name())
			} else {
				v.report(end(el), code, "Element '%s' cannot have character [children], because the type's content type is %s.", el.Name(), why)
			}
			break
		}
	}

	children := el.ChildElements()
	if t.nfa == nil {
		if len(children) > 0 {
			v.report(children[0], "cvc-complex-type.2.1", "Element '%s' must have no character or element information item [children], because the type's content type is empty.", el.Name())
		}
		return
	}

	n := t.nfa
	state := n.closure([]int{n.start})
	failed := false
	for _, c := range children {
		name := qname{c.Space, c.Local}
		if failed {
			// order is broken; still check what can be identified
			if d := n.declByName(name); d != nil {
				v.element(c, d)
			}
			continue
		}
		decl, wild, next := n.step(state, name)
		if wild != nil {
			state = next
			v.wildcardElement(c, wild)
			continue
		}
		if decl == nil {
			exp := n.expected(state)
			if len(exp) == 0 {
				v.report(c, "cvc-complex-type.2.4.d", "Invalid content was found starting with element '%s'. No child element is expected at this point.", qname{c.Space, c.Local}.braced())
			} else {
				v.report(c, "cvc-complex-type.2.4.a", "Invalid content was found starting with element '%s'. One of '{%s}' is expected.", qname{c.Space, c.Local}.braced(), strings.Join(exp, ", "))
			}
			failed = true
			if d := n.declByName(name); d != nil {
				v.element(c, d)
			}
			continue
		}
		state = next
		v.element(c, decl)
	}
	if !failed && !n.accepts(state) {
		v.report(end(el), "cvc-complex-type.2.4.b", "The content of element '%s' is not complete. One of '{%s}' is expected.", el.Name(), strings.Join(n.expected(state), ", "))
	}
}

// wildcardElement validates an element admitted by xs:any.
func (v *validator) wildcardElement(el *xmltree.Node, w *wildcard) {
	if w.process == "skip" {
		return
	}
	if d := v.s.elements[qname{el.Space, el.Local}]; d != nil {
		v.element(el, d)
		return
	}
	if w.process == "strict" {
		v.report(el, "cvc-complex-type.2.4.c", "The matching wildcard is strict, but no declaration can be found for element '%s'.", el.Name())
		return
	}
	// lax without a declaration: children are assessed laxly as well
	for _, c := range el.ChildElements() {
		if d := v.s.elements[qname{c.Space, c.Local}]; d != nil {
			v.element(c, d)
		}
	}
}
