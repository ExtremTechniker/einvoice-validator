// Package xsd validates documents against W3C XML Schemas. It implements the
// subset of XSD 1.0 that the ZUGFeRD / Factur-X schemas use (named and
// anonymous complex types with sequence/choice content, simple content
// extensions with attributes, simple type restrictions with facets) and
// refuses to load schemas that use anything else, so a schema can never be
// half-checked. Error messages follow Xerces, whose wording the KoSIT
// validator reports.
package xsd

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

const nsXS = "http://www.w3.org/2001/XMLSchema"

type qname struct{ space, local string }

func (q qname) String() string {
	if q.space == "" {
		return q.local
	}
	return `"` + q.space + `":` + q.local
}

// braced is how Xerces names the element it found: {"uri":local}, or just
// local without namespace.
func (q qname) braced() string {
	if q.space == "" {
		return q.local
	}
	return "{" + q.String() + "}"
}

// Schema is a compiled schema set. It is safe for concurrent use.
type Schema struct {
	elements map[qname]*elementDecl
	attrs    map[qname]*attributeDecl // global attribute declarations
	groups   map[qname]*xmltree.Node  // xs:attributeGroup definitions
	types    map[qname]any            // *complexType or *simpleType
	complex  []*complexType           // all complex types, compiled after loading
	loaded   map[string]bool
	pending  []func() error
}

type elementDecl struct {
	name     qname
	typeRef  qname
	typ      any // *complexType or *simpleType
	fixed    *string
	nillable bool
	abstract bool
}

type attributeDecl struct {
	space    string // namespace of a qualified (global or form=qualified) attribute
	name     string
	typ      *simpleType
	typeName string
	required bool
	fixed    *string
}

// wildcard is xs:any / xs:anyAttribute.
type wildcard struct {
	any     bool            // ##any
	not     map[string]bool // ##other: every namespace except these (and no namespace)
	allowed map[string]bool // explicit list (## local = "")
	process string          // strict, lax, skip
	text    string          // Xerces' rendering in messages
}

func (w *wildcard) allows(space string) bool {
	switch {
	case w.any:
		return true
	case w.not != nil:
		return space != "" && !w.not[space]
	}
	return w.allowed[space]
}

type complexType struct {
	name          string
	simpleContent *simpleType // non-nil: simple content
	attrs         []*attributeDecl
	anyAttr       *wildcard
	content       *particle // nil: empty content (or simple content)
	mixed         bool
	nfa           *nfa
	resolved      bool // derivation (complexContent / simpleContent) done
	resolve       func() error
}

type particleKind uint8

const (
	pElement particleKind = iota
	pSequence
	pChoice
	pAny
)

type particle struct {
	kind     particleKind
	min, max int // max -1 = unbounded
	children []*particle
	elem     *elementDecl
	wild     *wildcard
}

type simpleType struct {
	name       string // for messages
	builtin    string // primitive/derived builtin the type is based on
	whiteSpace string // preserve, replace, collapse
	enums      []string
	patterns   [][]*regexp.Regexp // one group per derivation step (AND), alternatives within (OR)
	length     *int
	minLength  *int
	maxLength  *int
	totalDig   *int
	fracDig    *int
	minIncl    *string
	maxIncl    *string
	minExcl    *string
	maxExcl    *string
}

// Load reads a schema and everything it imports or includes.
func Load(fsys fs.FS, file string) (*Schema, error) {
	s := &Schema{elements: map[qname]*elementDecl{}, attrs: map[qname]*attributeDecl{}, groups: map[qname]*xmltree.Node{},
		types: map[qname]any{}, loaded: map[string]bool{}}
	if err := s.loadFile(fsys, file); err != nil {
		return nil, err
	}
	for len(s.pending) > 0 {
		p := s.pending[0]
		s.pending = s.pending[1:]
		if err := p(); err != nil {
			return nil, err
		}
	}
	for _, ct := range s.complex {
		if err := ct.derive(); err != nil {
			return nil, err
		}
	}
	for _, ct := range s.complex {
		ct.compile()
	}
	return s, nil
}

type schemaDoc struct {
	s         *Schema
	file      string
	targetNS  string
	qualified bool
	attrQual  bool
}

func (s *Schema) loadFile(fsys fs.FS, file string) error {
	if s.loaded[file] {
		return nil
	}
	s.loaded[file] = true
	data, err := fs.ReadFile(fsys, file)
	if err != nil {
		return err
	}
	doc, err := xmltree.ParseTrusted(data, file)
	if err != nil {
		return fmt.Errorf("%s: %w", file, err)
	}
	root := doc.Element()
	if root.Space != nsXS || root.Local != "schema" {
		return fmt.Errorf("%s: not an XML schema", file)
	}
	sd := &schemaDoc{s: s, file: file}
	sd.targetNS, _ = root.Attr("targetNamespace")
	efd, _ := root.Attr("elementFormDefault")
	sd.qualified = efd == "qualified"
	afd, _ := root.Attr("attributeFormDefault")
	sd.attrQual = afd == "qualified"
	if sd.attrQual {
		return sd.errorf(root, "attributeFormDefault=qualified is not supported")
	}

	for _, el := range root.ChildElements() {
		if el.Space != nsXS {
			return sd.errorf(el, "unexpected element %s", el.Name())
		}
		switch el.Local {
		case "annotation":
		case "import", "include":
			loc, ok := el.Attr("schemaLocation")
			if !ok {
				return sd.errorf(el, "xs:%s without schemaLocation", el.Local)
			}
			if strings.Contains(loc, "://") {
				return sd.errorf(el, "remote schema %q is not loaded", loc)
			}
			if err := s.loadFile(fsys, path.Join(path.Dir(file), loc)); err != nil {
				return err
			}
		case "element":
			d, err := sd.elementDecl(el, true)
			if err != nil {
				return err
			}
			s.elements[d.name] = d
		case "complexType":
			name, _ := el.Attr("name")
			ct, err := sd.complexType(el)
			if err != nil {
				return err
			}
			s.types[qname{sd.targetNS, name}] = ct
		case "attribute":
			ad, err := sd.attribute(el)
			if err != nil {
				return err
			}
			ad.space = sd.targetNS
			s.attrs[qname{sd.targetNS, ad.name}] = ad
		case "attributeGroup":
			name, _ := el.Attr("name")
			s.groups[qname{sd.targetNS, name}] = el
		case "simpleType":
			name, _ := el.Attr("name")
			el := el
			q := qname{sd.targetNS, name}
			st := &simpleType{name: name}
			s.types[q] = st
			s.pending = append(s.pending, func() error { return sd.fillSimpleType(st, el) })
		default:
			return sd.errorf(el, "xs:%s is not supported", el.Local)
		}
	}
	return nil
}

func (sd *schemaDoc) errorf(el *xmltree.Node, format string, args ...any) error {
	return fmt.Errorf("%s line %d: %s", sd.file, el.Line, fmt.Sprintf(format, args...))
}

func (sd *schemaDoc) resolveQName(el *xmltree.Node, v string) (qname, error) {
	prefix, local, ok := strings.Cut(v, ":")
	if !ok {
		prefix, local = "", v
	}
	uri, found := el.LookupNS(prefix)
	if !found {
		return qname{}, sd.errorf(el, "undeclared prefix in %q", v)
	}
	return qname{uri, local}, nil
}

func (sd *schemaDoc) elementDecl(el *xmltree.Node, global bool) (*elementDecl, error) {
	if _, ok := el.Attr("substitutionGroup"); ok {
		return nil, sd.errorf(el, "xs:element/@substitutionGroup is not supported")
	}
	name, ok := el.Attr("name")
	if !ok {
		return nil, sd.errorf(el, "xs:element without name")
	}
	d := &elementDecl{name: qname{local: name}}
	if v, ok := el.Attr("fixed"); ok {
		d.fixed = &v
	}
	d.nillable = attrIs(el, "nillable", "true")
	d.abstract = attrIs(el, "abstract", "true")
	if global || sd.qualified {
		d.name.space = sd.targetNS
	}
	if form, ok := el.Attr("form"); ok {
		if form == "qualified" {
			d.name.space = sd.targetNS
		} else {
			d.name.space = ""
		}
	}
	if t, ok := el.Attr("type"); ok {
		q, err := sd.resolveQName(el, t)
		if err != nil {
			return nil, err
		}
		d.typeRef = q
		sd.s.pending = append(sd.s.pending, func() error {
			typ, err := sd.s.lookupType(q)
			if err != nil {
				return sd.errorf(el, "%v", err)
			}
			d.typ = typ
			return nil
		})
	}
	for _, c := range el.ChildElements() {
		switch c.Local {
		case "annotation":
		case "complexType":
			if d.typ != nil || d.typeRef != (qname{}) {
				return nil, sd.errorf(c, "element with both @type and an inline type")
			}
			ct, err := sd.complexType(c)
			if err != nil {
				return nil, err
			}
			d.typ = ct
		case "simpleType":
			st := &simpleType{name: "#anonymous"}
			if err := sd.fillSimpleType(st, c); err != nil {
				return nil, err
			}
			d.typ = st
		default:
			return nil, sd.errorf(c, "xs:%s inside xs:element is not supported", c.Local)
		}
	}
	if d.typ == nil && d.typeRef == (qname{}) {
		d.typ = anyType() // no type: xs:anyType
	}
	return d, nil
}

func attrIs(el *xmltree.Node, name, value string) bool {
	v, ok := el.Attr(name)
	return ok && strings.TrimSpace(v) == value
}

// anyType is xs:anyType: any attributes, any (lax) content, mixed.
func anyType() *complexType {
	w := &wildcard{any: true, process: "lax", text: "WC[##any]"}
	ct := &complexType{name: "anyType", anyAttr: w, mixed: true, resolved: true,
		content: &particle{kind: pAny, min: 0, max: -1, wild: w}}
	ct.compile()
	return ct
}

func (s *Schema) lookupType(q qname) (any, error) {
	if q.space == nsXS && q.local == "anyType" {
		return anyType(), nil
	}
	if q.space == nsXS {
		st, err := builtinType(q.local)
		if err != nil {
			return nil, err
		}
		return st, nil
	}
	t, ok := s.types[q]
	if !ok {
		return nil, fmt.Errorf("type %s is not defined", q)
	}
	return t, nil
}

func parseOccurs(sd *schemaDoc, el *xmltree.Node) (int, int, error) {
	min, max := 1, 1
	if v, ok := el.Attr("minOccurs"); ok {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return 0, 0, sd.errorf(el, "bad minOccurs %q", v)
		}
		min = n
	}
	if v, ok := el.Attr("maxOccurs"); ok {
		if v == "unbounded" {
			max = -1
		} else {
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 {
				return 0, 0, sd.errorf(el, "bad maxOccurs %q", v)
			}
			max = n
		}
	}
	if max >= 0 && max < min {
		return 0, 0, sd.errorf(el, "maxOccurs < minOccurs")
	}
	if max > 1000 || min > 1000 {
		return 0, 0, sd.errorf(el, "occurrence bounds above 1000 are not supported")
	}
	return min, max, nil
}

func (sd *schemaDoc) particle(el *xmltree.Node) (*particle, error) {
	min, max, err := parseOccurs(sd, el)
	if err != nil {
		return nil, err
	}
	p := &particle{min: min, max: max}
	switch el.Local {
	case "any":
		w, err := sd.wildcard(el)
		if err != nil {
			return nil, err
		}
		p.kind, p.wild = pAny, w
		return p, nil
	case "element":
		if ref, ok := el.Attr("ref"); ok {
			q, err := sd.resolveQName(el, ref)
			if err != nil {
				return nil, err
			}
			p.kind = pElement
			p.elem = &elementDecl{name: q} // replaced by the global declaration
			sd.s.pending = append(sd.s.pending, func() error {
				g, ok := sd.s.elements[q]
				if !ok {
					return sd.errorf(el, "element %s is not declared", q)
				}
				p.elem = g
				return nil
			})
			return p, nil
		}
		d, err := sd.elementDecl(el, false)
		if err != nil {
			return nil, err
		}
		p.kind, p.elem = pElement, d
		return p, nil
	case "sequence", "choice":
		p.kind = pSequence
		if el.Local == "choice" {
			p.kind = pChoice
		}
		for _, c := range el.ChildElements() {
			if c.Local == "annotation" {
				continue
			}
			cp, err := sd.particle(c)
			if err != nil {
				return nil, err
			}
			p.children = append(p.children, cp)
		}
		return p, nil
	}
	return nil, sd.errorf(el, "xs:%s is not supported in a content model", el.Local)
}

// prohibited marks an attribute use="prohibited" (removed in a restriction).
var prohibited = &simpleType{name: "#prohibited"}

func (sd *schemaDoc) attribute(el *xmltree.Node) (*attributeDecl, error) {
	use, _ := el.Attr("use")
	if ref, ok := el.Attr("ref"); ok {
		q, err := sd.resolveQName(el, ref)
		if err != nil {
			return nil, err
		}
		ad := &attributeDecl{space: q.space, name: q.local, required: use == "required"}
		if v, ok := el.Attr("fixed"); ok {
			ad.fixed = &v
		}
		if q.space == "http://www.w3.org/XML/1998/namespace" {
			st, _ := builtinType("string")
			ad.typ = st
			return ad, nil
		}
		var resolve func() error
		resolve = func() error {
			g, ok := sd.s.attrs[q]
			if !ok {
				return sd.errorf(el, "attribute %s is not declared", q)
			}
			if g.typ == nil { // global declaration not resolved yet
				sd.s.pending = append(sd.s.pending, resolve)
				return nil
			}
			ad.typ, ad.typeName = g.typ, g.typeName
			if ad.fixed == nil {
				ad.fixed = g.fixed
			}
			return nil
		}
		sd.s.pending = append(sd.s.pending, resolve)
		return ad, nil
	}
	name, ok := el.Attr("name")
	if !ok {
		return nil, sd.errorf(el, "xs:attribute without name")
	}
	ad := &attributeDecl{name: name}
	if form, _ := el.Attr("form"); form == "qualified" {
		ad.space = sd.targetNS
	}
	if v, ok := el.Attr("fixed"); ok {
		ad.fixed = &v
	}
	switch use {
	case "", "optional":
	case "required":
		ad.required = true
	case "prohibited":
		ad.typ = prohibited
		return ad, nil
	}
	t, ok := el.Attr("type")
	if !ok {
		// anonymous simple type
		for _, c := range el.ChildElements() {
			if c.Local == "simpleType" {
				st := &simpleType{name: "#anonymous"}
				if err := sd.fillSimpleType(st, c); err != nil {
					return nil, err
				}
				ad.typ = st
			}
		}
		if ad.typ == nil {
			st, _ := builtinType("anySimpleType")
			ad.typ = st
		}
		return ad, nil
	}
	q, err := sd.resolveQName(el, t)
	if err != nil {
		return nil, err
	}
	ad.typeName = q.local
	sd.s.pending = append(sd.s.pending, func() error {
		typ, err := sd.s.lookupType(q)
		if err != nil {
			return sd.errorf(el, "%v", err)
		}
		st, ok := typ.(*simpleType)
		if !ok {
			return sd.errorf(el, "attribute type %s is not a simple type", q)
		}
		ad.typ = st
		return nil
	})
	return ad, nil
}

func (sd *schemaDoc) complexType(el *xmltree.Node) (*complexType, error) {
	name, _ := el.Attr("name")
	ct := &complexType{name: name, mixed: attrIs(el, "mixed", "true"), resolved: true}
	sd.s.complex = append(sd.s.complex, ct)
	for _, c := range el.ChildElements() {
		if c.Space != nsXS {
			return nil, sd.errorf(c, "unexpected element %s", c.Name())
		}
		switch c.Local {
		case "annotation":
		case "sequence", "choice":
			if ct.content != nil {
				return nil, sd.errorf(c, "more than one content model")
			}
			p, err := sd.particle(c)
			if err != nil {
				return nil, err
			}
			ct.content = p
		case "attribute", "attributeGroup", "anyAttribute":
			if err := sd.attributeUse(ct, c); err != nil {
				return nil, err
			}
		case "simpleContent":
			if err := sd.simpleContent(ct, c); err != nil {
				return nil, err
			}
		case "complexContent":
			if err := sd.complexContent(ct, c); err != nil {
				return nil, err
			}
		default:
			return nil, sd.errorf(c, "xs:%s in complexType is not supported", c.Local)
		}
	}
	return ct, nil
}

func (sd *schemaDoc) simpleContent(ct *complexType, el *xmltree.Node) error {
	for _, c := range el.ChildElements() {
		switch c.Local {
		case "annotation":
		case "extension":
			if err := sd.simpleContentExtension(ct, c); err != nil {
				return err
			}
		case "restriction":
			if err := sd.simpleContentRestriction(ct, c); err != nil {
				return err
			}
		default:
			return sd.errorf(c, "xs:simpleContent/xs:%s is not supported", c.Local)
		}
	}
	return nil
}

func (sd *schemaDoc) simpleContentExtension(ct *complexType, c *xmltree.Node) error {
	base, ok := c.Attr("base")
	if !ok {
		return sd.errorf(c, "extension without base")
	}
	q, err := sd.resolveQName(c, base)
	if err != nil {
		return err
	}
	tmp := &complexType{resolved: true}
	for _, a := range c.ChildElements() {
		switch a.Local {
		case "annotation":
		case "attribute", "attributeGroup", "anyAttribute":
			if err := sd.attributeUse(tmp, a); err != nil {
				return err
			}
		default:
			return sd.errorf(a, "xs:%s in simpleContent/extension is not supported", a.Local)
		}
	}
	ct.simpleContent = &simpleType{name: "#pending"}
	ct.resolved = false
	prev := ct.resolve
	ct.resolve = func() error {
		if prev != nil {
			if err := prev(); err != nil {
				return err
			}
		}
		if err := tmp.derive(); err != nil {
			return err
		}
		typ, err := sd.s.lookupType(q)
		if err != nil {
			return sd.errorf(c, "%v", err)
		}
		switch t := typ.(type) {
		case *simpleType:
			ct.simpleContent = t
			ct.attrs = mergeAttrs(nil, tmp.attrs)
			ct.anyAttr = tmp.anyAttr
		case *complexType:
			if err := t.derive(); err != nil {
				return err
			}
			if t.simpleContent == nil {
				return sd.errorf(c, "simpleContent extension of a complex type without simple content")
			}
			ct.simpleContent = t.simpleContent
			ct.attrs = mergeAttrs(t.attrs, tmp.attrs)
			ct.anyAttr = t.anyAttr
			if tmp.anyAttr != nil {
				ct.anyAttr = tmp.anyAttr
			}
		}
		return nil
	}
	return nil
}

func (sd *schemaDoc) fillSimpleType(st *simpleType, el *xmltree.Node) error {
	var restr *xmltree.Node
	for _, c := range el.ChildElements() {
		switch c.Local {
		case "annotation":
		case "restriction":
			restr = c
		default:
			return sd.errorf(c, "xs:simpleType/xs:%s is not supported", c.Local)
		}
	}
	if restr == nil {
		return sd.errorf(el, "simpleType without restriction")
	}
	baseAttr, ok := restr.Attr("base")
	if !ok {
		return sd.errorf(restr, "restriction without base (inline base type) is not supported")
	}
	q, err := sd.resolveQName(restr, baseAttr)
	if err != nil {
		return err
	}
	typ, err := sd.s.lookupType(q)
	if err != nil {
		return sd.errorf(restr, "%v", err)
	}
	base, ok := typ.(*simpleType)
	if !ok {
		return sd.errorf(restr, "base %s is not a simple type", q)
	}
	if base.builtin == "" {
		// base is a user type that is not filled in yet
		sd.s.pending = append(sd.s.pending, func() error { return sd.fillSimpleType(st, el) })
		return nil
	}
	return sd.restrictSimple(st, base, restr)
}

// compileXSDRegex translates an XML Schema regular expression (implicitly
// anchored) to Go.
func compileXSDRegex(p string) (*regexp.Regexp, error) {
	if strings.Contains(p, `\i`) || strings.Contains(p, `\c`) || strings.Contains(p, `\I`) || strings.Contains(p, `\C`) {
		return nil, fmt.Errorf("pattern %q uses \\i/\\c which are not supported", p)
	}
	return regexp.Compile(`^(?:` + p + `)$`)
}
