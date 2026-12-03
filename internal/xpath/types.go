package xpath

import (
	"fmt"
	"math"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

// AType is the type of an atomic value.
type AType uint8

const (
	TUntyped AType = iota // xs:untypedAtomic
	TString
	TBoolean
	TDecimal
	TInteger
	TDouble
	TAnyURI
	TDate
)

var typeNames = map[AType]string{
	TUntyped: "xs:untypedAtomic", TString: "xs:string", TBoolean: "xs:boolean",
	TDecimal: "xs:decimal", TInteger: "xs:integer", TDouble: "xs:double", TAnyURI: "xs:anyURI", TDate: "xs:date",
}

func (t AType) String() string { return typeNames[t] }

func (t AType) numeric() bool { return t == TDecimal || t == TInteger || t == TDouble }

func (t AType) stringLike() bool { return t == TString || t == TAnyURI || t == TUntyped }

// Atomic is an atomic value.
type Atomic struct {
	T AType
	S string  // untyped, string, anyURI
	B bool    // boolean
	D Decimal // decimal, integer
	F float64 // double
}

// Item is a *xmltree.Node or an Atomic.
type Item any

// Sequence is an XPath sequence.
type Sequence []Item

// Error is an XPath dynamic or type error.
type Error struct {
	Code string
	Msg  string
}

func (e *Error) Error() string { return e.Code + ": " + e.Msg }

func errorf(code, format string, args ...any) *Error {
	return &Error{Code: code, Msg: fmt.Sprintf(format, args...)}
}

func str(s string) Atomic      { return Atomic{T: TString, S: s} }
func untyped(s string) Atomic  { return Atomic{T: TUntyped, S: s} }
func boolean(b bool) Atomic    { return Atomic{T: TBoolean, B: b} }
func double(f float64) Atomic  { return Atomic{T: TDouble, F: f} }
func integer(i int64) Atomic   { return Atomic{T: TInteger, D: decFromInt64(i)} }
func decimal(d Decimal) Atomic { return Atomic{T: TDecimal, D: d} }
func single(i Item) Sequence   { return Sequence{i} }
func boolSeq(b bool) Sequence  { return Sequence{boolean(b)} }
func strSeq(s string) Sequence { return Sequence{str(s)} }
func intSeq(i int64) Sequence  { return Sequence{integer(i)} }

// String is the canonical string form.
func (a Atomic) String() string {
	switch a.T {
	case TBoolean:
		if a.B {
			return "true"
		}
		return "false"
	case TDecimal, TInteger:
		return a.D.String()
	case TDouble:
		return formatDouble(a.F)
	default:
		return a.S
	}
}

// atomize returns the typed values of a sequence (no schema: nodes are untyped).
func atomize(s Sequence) Sequence {
	allAtomic := true
	for _, it := range s {
		if _, ok := it.(Atomic); !ok {
			allAtomic = false
			break
		}
	}
	if allAtomic {
		return s
	}
	out := make(Sequence, 0, len(s))
	for _, it := range s {
		switch v := it.(type) {
		case Atomic:
			out = append(out, v)
		case *xmltree.Node:
			out = append(out, atomizeNode(v))
		}
	}
	return out
}

func atomizeNode(n *xmltree.Node) Atomic {
	switch n.Kind {
	case xmltree.CommentNode, xmltree.PINode:
		return str(n.Value)
	default:
		return untyped(n.StringValue())
	}
}

// stringValue returns fn:string of an item.
func stringValue(it Item) string {
	switch v := it.(type) {
	case Atomic:
		return v.String()
	case *xmltree.Node:
		return v.StringValue()
	}
	return ""
}

// atomizeOpt atomizes a sequence that must hold at most one item.
func atomizeOpt(s Sequence, what string) (Atomic, bool, error) {
	a := atomize(s)
	switch len(a) {
	case 0:
		return Atomic{}, false, nil
	case 1:
		return a[0].(Atomic), true, nil
	default:
		return Atomic{}, false, errorf("XPTY0004", "A sequence of more than one item is not allowed as %s (%s, %s, ...)", what, describe(a[0]), describe(a[1]))
	}
}

func describe(it Item) string {
	switch v := it.(type) {
	case Atomic:
		return fmt.Sprintf("%q", v.String())
	case *xmltree.Node:
		return "<" + v.Name() + ">"
	}
	return "?"
}

// ebv computes the effective boolean value.
func ebv(s Sequence) (bool, error) {
	if len(s) == 0 {
		return false, nil
	}
	if _, ok := s[0].(*xmltree.Node); ok {
		return true, nil
	}
	if len(s) > 1 {
		return false, errorf("FORG0006", "Effective boolean value is not defined for a sequence of two or more items starting with an atomic value")
	}
	a := s[0].(Atomic)
	switch a.T {
	case TBoolean:
		return a.B, nil
	case TString, TUntyped, TAnyURI:
		return a.S != "", nil
	case TDecimal, TInteger:
		return a.D.Sign() != 0, nil
	case TDouble:
		return a.F != 0 && !math.IsNaN(a.F), nil
	}
	return false, errorf("FORG0006", "Effective boolean value is not defined for %s", a.T)
}

// cast converts a to type t (cast as / constructor functions).
func cast(a Atomic, t AType) (Atomic, error) {
	if a.T == t {
		return a, nil
	}
	fail := func() (Atomic, error) {
		return Atomic{}, errorf("FORG0001", "Cannot convert %s %q to %s", a.T, a.String(), t)
	}
	switch t {
	case TString:
		return str(a.String()), nil
	case TUntyped:
		return untyped(a.String()), nil
	case TDate:
		if a.T.stringLike() {
			return parseDate(a.S)
		}
	case TAnyURI:
		if a.T.stringLike() {
			return Atomic{T: TAnyURI, S: strings.TrimSpace(a.S)}, nil
		}
	case TBoolean:
		switch {
		case a.T.stringLike():
			switch strings.TrimSpace(a.S) {
			case "true", "1":
				return boolean(true), nil
			case "false", "0":
				return boolean(false), nil
			}
			return fail()
		case a.T == TDouble:
			return boolean(a.F != 0 && !math.IsNaN(a.F)), nil
		case a.T == TDecimal || a.T == TInteger:
			return boolean(a.D.Sign() != 0), nil
		}
	case TDouble:
		switch {
		case a.T.stringLike():
			f, ok := parseDouble(a.S)
			if !ok {
				return fail()
			}
			return double(f), nil
		case a.T == TDecimal || a.T == TInteger:
			return double(a.D.Float()), nil
		case a.T == TBoolean:
			if a.B {
				return double(1), nil
			}
			return double(0), nil
		}
	case TDecimal:
		switch {
		case a.T.stringLike():
			d, ok := ParseDecimal(a.S)
			if !ok {
				return fail()
			}
			return decimal(d), nil
		case a.T == TInteger:
			return decimal(a.D), nil
		case a.T == TDouble:
			d, ok := decFromFloat(a.F)
			if !ok {
				return Atomic{}, errorf("FOCA0002", "Cannot convert %s to xs:decimal", formatDouble(a.F))
			}
			return decimal(d), nil
		case a.T == TBoolean:
			if a.B {
				return decimal(decFromInt64(1)), nil
			}
			return decimal(decFromInt64(0)), nil
		}
	case TInteger:
		switch {
		case a.T.stringLike():
			s := strings.TrimSpace(a.S)
			d, ok := ParseDecimal(s)
			if !ok || strings.Contains(s, ".") {
				return fail()
			}
			return Atomic{T: TInteger, D: d}, nil
		case a.T == TDecimal:
			return Atomic{T: TInteger, D: truncate(a.D)}, nil
		case a.T == TDouble:
			if math.IsNaN(a.F) || math.IsInf(a.F, 0) {
				return Atomic{}, errorf("FOCA0002", "Cannot convert %s to xs:integer", formatDouble(a.F))
			}
			d, _ := decFromFloat(math.Trunc(a.F))
			return Atomic{T: TInteger, D: d}, nil
		case a.T == TBoolean:
			if a.B {
				return integer(1), nil
			}
			return integer(0), nil
		}
	}
	return Atomic{}, errorf("XPTY0004", "Cannot cast %s to %s", a.T, t)
}

func truncate(d Decimal) Decimal {
	if d.Sign() >= 0 {
		return d.Floor()
	}
	return d.Neg().Floor().Neg()
}

// numericPromote brings two numeric values to a common type.
func numericPromote(a, b Atomic) (Atomic, Atomic) {
	if a.T == b.T {
		return a, b
	}
	if a.T == TDouble || b.T == TDouble {
		x, _ := cast(a, TDouble)
		y, _ := cast(b, TDouble)
		return x, y
	}
	// decimal + integer
	return Atomic{T: TDecimal, D: a.D}, Atomic{T: TDecimal, D: b.D}
}

// compareAtomic compares two atomic values of comparable types. It returns
// -1, 0, 1, or 2 for "unordered" (NaN).
func compareAtomic(a, b Atomic) (int, error) {
	switch {
	case a.T.numeric() && b.T.numeric():
		x, y := numericPromote(a, b)
		if x.T == TDouble {
			switch {
			case math.IsNaN(x.F) || math.IsNaN(y.F):
				return 2, nil
			case x.F < y.F:
				return -1, nil
			case x.F > y.F:
				return 1, nil
			}
			return 0, nil
		}
		return x.D.Cmp(y.D), nil
	case a.T.stringLike() && b.T.stringLike():
		return strings.Compare(a.S, b.S), nil
	case a.T == TDate && b.T == TDate:
		switch {
		case a.F < b.F:
			return -1, nil
		case a.F > b.F:
			return 1, nil
		}
		return 0, nil
	case a.T == TBoolean && b.T == TBoolean:
		switch {
		case a.B == b.B:
			return 0, nil
		case !a.B:
			return -1, nil
		}
		return 1, nil
	}
	return 0, errorf("XPTY0004", "Cannot compare %s to %s", a.T, b.T)
}
