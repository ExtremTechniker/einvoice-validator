package xpath

import (
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
)

// Decimal is an arbitrary precision xs:decimal: u * 10^-scale.
type Decimal struct {
	u     *big.Int
	scale int32
}

// divPrecision is the minimum number of fractional digits of a decimal
// division, as in Saxon (BigDecimalValue.DIVIDE_PRECISION).
const divPrecision = 18

var (
	bigTen      = big.NewInt(10)
	decimalExpr = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)$`)
)

func pow10(n int32) *big.Int {
	return new(big.Int).Exp(bigTen, big.NewInt(int64(n)), nil)
}

func decFromInt64(i int64) Decimal { return Decimal{u: big.NewInt(i)} }

// ParseDecimal parses the xs:decimal lexical form (surrounding whitespace allowed).
func ParseDecimal(s string) (Decimal, bool) {
	s = strings.TrimSpace(s)
	if !decimalExpr.MatchString(s) {
		return Decimal{}, false
	}
	neg := false
	switch s[0] {
	case '-':
		neg = true
		s = s[1:]
	case '+':
		s = s[1:]
	}
	intPart, frac, _ := strings.Cut(s, ".")
	// trailing fraction zeros do not change the value; dropping them here
	// keeps norm from removing them one division at a time
	frac = strings.TrimRight(frac, "0")
	if intPart == "" && frac == "" {
		intPart = "0"
	}
	u, ok := new(big.Int).SetString(intPart+frac, 10)
	if !ok {
		return Decimal{}, false
	}
	if neg {
		u.Neg(u)
	}
	return Decimal{u: u, scale: int32(len(frac))}.norm(), true
}

// decFromFloat converts a double like Saxon (shortest round-trip digits).
func decFromFloat(f float64) (Decimal, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return Decimal{}, false
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	return ParseDecimal(s)
}

func (d Decimal) norm() Decimal {
	if d.u == nil {
		return Decimal{u: new(big.Int)}
	}
	if d.u.Sign() == 0 {
		return Decimal{u: new(big.Int)}
	}
	u := new(big.Int).Set(d.u)
	scale := d.scale
	if scale > 64 {
		// many digits: count the trailing zeros once and divide them all
		// away in one step instead of one QuoRem per digit
		digits := u.Text(10)
		k := int32(len(digits) - len(strings.TrimRight(digits, "0")))
		k = min(k, scale)
		if k > 0 {
			u.Quo(u, pow10(k))
			scale -= k
		}
		return Decimal{u: u, scale: scale}
	}
	r := new(big.Int)
	for scale > 0 {
		q, m := new(big.Int).QuoRem(u, bigTen, r)
		if m.Sign() != 0 {
			break
		}
		u = q
		scale--
	}
	return Decimal{u: u, scale: scale}
}

func align(a, b Decimal) (*big.Int, *big.Int, int32) {
	switch {
	case a.scale == b.scale:
		return a.u, b.u, a.scale
	case a.scale < b.scale:
		return new(big.Int).Mul(a.u, pow10(b.scale-a.scale)), b.u, b.scale
	default:
		return a.u, new(big.Int).Mul(b.u, pow10(a.scale-b.scale)), a.scale
	}
}

func (d Decimal) Add(o Decimal) Decimal {
	x, y, s := align(d, o)
	return Decimal{u: new(big.Int).Add(x, y), scale: s}.norm()
}

func (d Decimal) Sub(o Decimal) Decimal {
	x, y, s := align(d, o)
	return Decimal{u: new(big.Int).Sub(x, y), scale: s}.norm()
}

func (d Decimal) Mul(o Decimal) Decimal {
	return Decimal{u: new(big.Int).Mul(d.u, o.u), scale: d.scale + o.scale}.norm()
}

// Div divides with max(18, scale(d), scale(o)) fractional digits, rounding
// half down, like Saxon's decimal division.
func (d Decimal) Div(o Decimal) (Decimal, bool) {
	if o.u.Sign() == 0 {
		return Decimal{}, false
	}
	scale := max(int32(divPrecision), d.scale, o.scale)
	// result = d.u*10^(scale - d.scale + o.scale) / o.u
	shift := scale - d.scale + o.scale
	num := new(big.Int).Set(d.u)
	den := new(big.Int).Set(o.u)
	if shift >= 0 {
		num.Mul(num, pow10(shift))
	} else {
		den.Mul(den, pow10(-shift))
	}
	neg := (num.Sign() < 0) != (den.Sign() < 0)
	num.Abs(num)
	den.Abs(den)
	q, r := new(big.Int).QuoRem(num, den, new(big.Int))
	// half down: round up only if remainder > half
	if new(big.Int).Mul(r, big.NewInt(2)).Cmp(den) > 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return Decimal{u: q, scale: scale}.norm(), true
}

// IDiv is integer division truncating toward zero.
func (d Decimal) IDiv(o Decimal) (Decimal, bool) {
	if o.u.Sign() == 0 {
		return Decimal{}, false
	}
	x, y, _ := align(d, o)
	return Decimal{u: new(big.Int).Quo(x, y)}, true
}

// Mod returns the remainder with the sign of the dividend.
func (d Decimal) Mod(o Decimal) (Decimal, bool) {
	if o.u.Sign() == 0 {
		return Decimal{}, false
	}
	x, y, s := align(d, o)
	return Decimal{u: new(big.Int).Rem(x, y), scale: s}.norm(), true
}

func (d Decimal) Neg() Decimal { return Decimal{u: new(big.Int).Neg(d.u), scale: d.scale} }

func (d Decimal) Abs() Decimal { return Decimal{u: new(big.Int).Abs(d.u), scale: d.scale} }

func (d Decimal) Sign() int { return d.u.Sign() }

func (d Decimal) Cmp(o Decimal) int {
	x, y, _ := align(d, o)
	return x.Cmp(y)
}

// floorDiv returns floor(u / 10^scale).
func (d Decimal) Floor() Decimal {
	if d.scale <= 0 {
		return d
	}
	q, m := new(big.Int).DivMod(d.u, pow10(d.scale), new(big.Int)) // Euclidean: m >= 0
	_ = m
	return Decimal{u: q}
}

func (d Decimal) Ceiling() Decimal {
	f := d.Floor()
	if f.Cmp(d) == 0 {
		return f
	}
	return f.Add(decFromInt64(1))
}

// Round rounds half toward positive infinity (fn:round).
func (d Decimal) Round() Decimal {
	half := Decimal{u: big.NewInt(5), scale: 1}
	return d.Add(half).Floor()
}

// IsInteger reports whether d has no fractional part.
func (d Decimal) IsInteger() bool { return d.norm().scale <= 0 }

func (d Decimal) Float() float64 {
	f, _ := strconv.ParseFloat(d.String(), 64)
	return f
}

// String is the canonical xs:decimal representation (no trailing zeros, no
// exponent, integers without a decimal point).
func (d Decimal) String() string {
	n := d.norm()
	if n.scale <= 0 {
		u := n.u
		if n.scale < 0 {
			u = new(big.Int).Mul(u, pow10(-n.scale))
		}
		return u.String()
	}
	s := new(big.Int).Abs(n.u).String()
	for int32(len(s)) <= n.scale {
		s = "0" + s
	}
	pos := int32(len(s)) - n.scale
	out := s[:pos] + "." + s[pos:]
	if n.u.Sign() < 0 {
		out = "-" + out
	}
	return out
}

// formatDouble renders an xs:double like XPath 2.0 / Saxon.
func formatDouble(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "INF"
	case math.IsInf(f, -1):
		return "-INF"
	case f == 0:
		if math.Signbit(f) {
			return "-0"
		}
		return "0"
	}
	a := math.Abs(f)
	if a >= 1e-6 && a < 1e6 {
		s := strconv.FormatFloat(f, 'f', -1, 64)
		return s
	}
	// scientific: mantissa always has a fractional part: 1.0E7
	s := strconv.FormatFloat(f, 'E', -1, 64)
	mant, exp, _ := strings.Cut(s, "E")
	if !strings.Contains(mant, ".") {
		mant += ".0"
	}
	e, _ := strconv.Atoi(exp)
	return mant + "E" + strconv.Itoa(e)
}

var doubleExpr = regexp.MustCompile(`^[+-]?((\d+(\.\d*)?)|(\.\d+))([eE][+-]?\d+)?$`)

// parseDouble parses the xs:double lexical space (whitespace trimmed).
func parseDouble(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	switch s {
	case "INF", "+INF":
		return math.Inf(1), true
	case "-INF":
		return math.Inf(-1), true
	case "NaN":
		return math.NaN(), true
	}
	if !doubleExpr.MatchString(s) {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		// out of range values round to +-INF / 0, as in Java
		var ne *strconv.NumError
		if ok := asNumError(err, &ne); ok && ne.Err == strconv.ErrRange {
			return f, true
		}
		return 0, false
	}
	return f, true
}

func asNumError(err error, target **strconv.NumError) bool {
	ne, ok := err.(*strconv.NumError)
	if ok {
		*target = ne
	}
	return ok
}
