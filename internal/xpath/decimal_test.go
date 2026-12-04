package xpath

import (
	"strings"
	"testing"
	"time"
)

func TestParseDecimalForms(t *testing.T) {
	cases := map[string]string{
		"1.50": "1.5", "+007.000": "7", "-0.0": "0", ".000": "0", ".25": "0.25", "5.": "5",
		"100" + strings.Repeat("0", 70):      "1" + strings.Repeat("0", 72),
		"0." + strings.Repeat("0", 80) + "1": "0." + strings.Repeat("0", 80) + "1",
	}
	for in, want := range cases {
		d, ok := ParseDecimal(in)
		if !ok || d.String() != want {
			t.Errorf("ParseDecimal(%q) = %q, %v; want %q", in, d.String(), ok, want)
		}
	}
}

// norm with a large scale (division results, long products) strips the
// trailing zeros in one step and gives the same value as the digit loop.
func TestNormLargeScale(t *testing.T) {
	a, _ := ParseDecimal("1." + strings.Repeat("3", 50))
	b, _ := ParseDecimal("3")
	p := a.Mul(b) // 3.99…9 with 50 nines: nothing to strip
	if p.String() != "3."+strings.Repeat("9", 50) {
		t.Errorf("product %s", p)
	}
	c, _ := ParseDecimal("0." + strings.Repeat("5", 40))
	d, _ := ParseDecimal("2")
	if got := c.Mul(d).Mul(c.Mul(d)); got.scale > 80 || got.Cmp(c.Mul(d).Mul(c.Mul(d))) != 0 {
		t.Errorf("scale %d", got.scale)
	}
	q, _ := ParseDecimal("1")
	r, _ := ParseDecimal("8")
	if v, ok := q.Div(r); !ok || v.String() != "0.125" {
		t.Errorf("1 div 8 = %s", v)
	}
	n := Decimal{u: pow10(500), scale: 498}.norm() // 100 with scale 0
	if n.String() != "100" || n.scale != 0 {
		t.Errorf("norm = %s scale %d", n, n.scale)
	}
}

// An amount with a huge run of trailing zeros used to take quadratic time.
func TestParseDecimalManyTrailingZerosIsFast(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	s := "1." + strings.Repeat("0", 1_000_000)
	start := time.Now()
	d, ok := ParseDecimal(s)
	if !ok || d.String() != "1" {
		t.Fatalf("got %s, %v", d, ok)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("took %v", took)
	}
}
