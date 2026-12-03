package xsd

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

// wildcard parses xs:any / xs:anyAttribute.
func (sd *schemaDoc) wildcard(el *xmltree.Node) (*wildcard, error) {
	w := &wildcard{process: "strict"}
	if v, ok := el.Attr("processContents"); ok {
		switch v {
		case "strict", "lax", "skip":
			w.process = v
		default:
			return nil, sd.errorf(el, "bad processContents %q", v)
		}
	}
	ns, ok := el.Attr("namespace")
	if !ok {
		ns = "##any"
	}
	ns = strings.TrimSpace(ns)
	switch ns {
	case "##any":
		w.any = true
		w.text = "WC[##any]"
	case "##other":
		w.not = map[string]bool{sd.targetNS: true}
		w.text = fmt.Sprintf(`WC[##other:"%s"]`, sd.targetNS)
	default:
		w.allowed = map[string]bool{}
		var parts []string
		for _, t := range strings.Fields(ns) {
			switch t {
			case "##local":
				w.allowed[""] = true
				parts = append(parts, `""`)
			case "##targetNamespace":
				w.allowed[sd.targetNS] = true
				parts = append(parts, `"`+sd.targetNS+`"`)
			default:
				w.allowed[t] = true
				parts = append(parts, `"`+t+`"`)
			}
		}
		w.text = "WC[" + strings.Join(parts, ",") + "]"
	}
	return w, nil
}

// attributeUse adds xs:attribute, xs:attributeGroup (ref) or xs:anyAttribute.
func (sd *schemaDoc) attributeUse(ct *complexType, el *xmltree.Node) error {
	switch el.Local {
	case "attribute":
		ad, err := sd.attribute(el)
		if err != nil {
			return err
		}
		ct.attrs = append(ct.attrs, ad)
	case "anyAttribute":
		w, err := sd.wildcard(el)
		if err != nil {
			return err
		}
		ct.anyAttr = w
	case "attributeGroup":
		ref, ok := el.Attr("ref")
		if !ok {
			return sd.errorf(el, "xs:attributeGroup without ref")
		}
		q, err := sd.resolveQName(el, ref)
		if err != nil {
			return err
		}
		// the group may be defined later; expand it once everything is read
		ct.resolved = false
		prev := ct.resolve
		ct.resolve = func() error {
			if prev != nil {
				if err := prev(); err != nil {
					return err
				}
			}
			g, ok := sd.s.groups[q]
			if !ok {
				return sd.errorf(el, "attribute group %s is not defined", q)
			}
			gsd := &schemaDoc{s: sd.s, file: sd.file, targetNS: q.space}
			for _, c := range g.ChildElements() {
				switch c.Local {
				case "annotation":
				case "attribute", "attributeGroup", "anyAttribute":
					if err := gsd.attributeUse(ct, c); err != nil {
						return err
					}
				default:
					return gsd.errorf(c, "xs:%s in xs:attributeGroup is not supported", c.Local)
				}
			}
			return nil
		}
	}
	return nil
}

// complexContent records an extension or restriction of a complex type; it
// is applied in derive, when the base is complete.
func (sd *schemaDoc) complexContent(ct *complexType, el *xmltree.Node) error {
	if attrIs(el, "mixed", "true") {
		ct.mixed = true
	}
	var d *xmltree.Node
	for _, c := range el.ChildElements() {
		switch c.Local {
		case "annotation":
		case "extension", "restriction":
			d = c
		default:
			return sd.errorf(c, "xs:complexContent/xs:%s is not supported", c.Local)
		}
	}
	if d == nil {
		return sd.errorf(el, "xs:complexContent without extension or restriction")
	}
	baseAttr, ok := d.Attr("base")
	if !ok {
		return sd.errorf(d, "%s without base", d.Local)
	}
	baseQ, err := sd.resolveQName(d, baseAttr)
	if err != nil {
		return err
	}
	var own *particle
	var ownAttrs []*attributeDecl
	tmp := &complexType{resolved: true}
	for _, c := range d.ChildElements() {
		switch c.Local {
		case "annotation":
		case "sequence", "choice":
			if own, err = sd.particle(c); err != nil {
				return err
			}
		case "attribute", "attributeGroup", "anyAttribute":
			if err := sd.attributeUse(tmp, c); err != nil {
				return err
			}
		default:
			return sd.errorf(c, "xs:%s in xs:complexContent/xs:%s is not supported", c.Local, d.Local)
		}
	}
	ext := d.Local == "extension"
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
		ownAttrs = tmp.attrs
		typ, err := sd.s.lookupType(baseQ)
		if err != nil {
			return sd.errorf(d, "%v", err)
		}
		base, ok := typ.(*complexType)
		if !ok {
			return sd.errorf(d, "complexContent base %s is not a complex type", baseQ)
		}
		if err := base.derive(); err != nil {
			return err
		}
		if ext {
			switch {
			case base.content == nil:
				ct.content = own
			case own == nil:
				ct.content = base.content
			default:
				ct.content = &particle{kind: pSequence, min: 1, max: 1, children: []*particle{base.content, own}}
			}
			ct.attrs = mergeAttrs(base.attrs, ownAttrs)
			ct.anyAttr = base.anyAttr
			if tmp.anyAttr != nil {
				ct.anyAttr = tmp.anyAttr
			}
			ct.mixed = ct.mixed || base.mixed
		} else {
			ct.content = own
			ct.attrs = mergeAttrs(base.attrs, ownAttrs)
			ct.anyAttr = tmp.anyAttr
		}
		return nil
	}
	return nil
}

// mergeAttrs is base's attribute uses overridden (by name) by own; uses
// marked prohibited are dropped.
func mergeAttrs(base, own []*attributeDecl) []*attributeDecl {
	var out []*attributeDecl
	for _, b := range base {
		replaced := false
		for _, o := range own {
			if o.name == b.name && o.space == b.space {
				replaced = true
			}
		}
		if !replaced {
			out = append(out, b)
		}
	}
	for _, o := range own {
		if o.typ != prohibited {
			out = append(out, o)
		}
	}
	return out
}

// simpleContentRestriction restricts a complex type with simple content:
// facets apply to the base's simple content, attributes may be overridden.
func (sd *schemaDoc) simpleContentRestriction(ct *complexType, el *xmltree.Node) error {
	baseAttr, ok := el.Attr("base")
	if !ok {
		return sd.errorf(el, "restriction without base")
	}
	baseQ, err := sd.resolveQName(el, baseAttr)
	if err != nil {
		return err
	}
	tmp := &complexType{resolved: true}
	for _, c := range el.ChildElements() {
		switch c.Local {
		case "attribute", "attributeGroup", "anyAttribute":
			if err := sd.attributeUse(tmp, c); err != nil {
				return err
			}
		case "simpleType":
			return sd.errorf(c, "inline simpleType in simpleContent/restriction is not supported")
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
		typ, err := sd.s.lookupType(baseQ)
		if err != nil {
			return sd.errorf(el, "%v", err)
		}
		var baseST *simpleType
		var baseAttrs []*attributeDecl
		var baseAny *wildcard
		switch b := typ.(type) {
		case *simpleType:
			baseST = b
		case *complexType:
			if err := b.derive(); err != nil {
				return err
			}
			if b.simpleContent == nil {
				return sd.errorf(el, "simpleContent restriction of %s, which has no simple content", baseQ)
			}
			baseST, baseAttrs, baseAny = b.simpleContent, b.attrs, b.anyAttr
		}
		st := &simpleType{}
		if err := sd.restrictSimple(st, baseST, el); err != nil {
			return err
		}
		if st.name == "" {
			st.name = baseST.name
		}
		ct.simpleContent = st
		ct.attrs = mergeAttrs(baseAttrs, tmp.attrs)
		ct.anyAttr = baseAny
		if tmp.anyAttr != nil {
			ct.anyAttr = tmp.anyAttr
		}
		return nil
	}
	return nil
}

// derive applies the type's pending derivation (and attribute groups).
func (ct *complexType) derive() error {
	if ct.resolved {
		return nil
	}
	if ct.resolve == nil {
		return fmt.Errorf("type %s: circular derivation", ct.name)
	}
	r := ct.resolve
	ct.resolve = nil // cycle guard
	if err := r(); err != nil {
		return err
	}
	ct.resolved = true
	return nil
}

// restrictSimple derives st from base with the facets of the restriction el.
func (sd *schemaDoc) restrictSimple(st *simpleType, base *simpleType, restr *xmltree.Node) error {
	name := st.name
	*st = *base
	st.name = name
	st.enums = nil
	st.patterns = append([][]*regexp.Regexp{}, base.patterns...)

	var pats []*regexp.Regexp
	var enums []string
	for _, f := range restr.ChildElements() {
		v, _ := f.Attr("value")
		intVal := func() (*int, error) {
			n, err := strconv.Atoi(v)
			if err != nil {
				return nil, sd.errorf(f, "bad facet value %q", v)
			}
			return &n, nil
		}
		var err error
		switch f.Local {
		case "annotation", "attribute", "attributeGroup", "anyAttribute", "simpleType":
		case "enumeration":
			enums = append(enums, v)
		case "pattern":
			re, err := compileXSDRegex(v)
			if err != nil {
				return sd.errorf(f, "%v", err)
			}
			pats = append(pats, re)
		case "length":
			st.length, err = intVal()
		case "minLength":
			st.minLength, err = intVal()
		case "maxLength":
			st.maxLength, err = intVal()
		case "totalDigits":
			st.totalDig, err = intVal()
		case "fractionDigits":
			st.fracDig, err = intVal()
		case "minInclusive":
			st.minIncl = &v
		case "maxInclusive":
			st.maxIncl = &v
		case "minExclusive":
			st.minExcl = &v
		case "maxExclusive":
			st.maxExcl = &v
		case "whiteSpace":
			st.whiteSpace = v
		default:
			return sd.errorf(f, "facet xs:%s is not supported", f.Local)
		}
		if err != nil {
			return err
		}
	}
	if len(enums) > 0 {
		st.enums = enums
	} else {
		st.enums = base.enums
	}
	if len(pats) > 0 {
		st.patterns = append(st.patterns, pats)
	}
	return nil
}
