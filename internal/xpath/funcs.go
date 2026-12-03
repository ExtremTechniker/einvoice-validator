package xpath

import (
	"math"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

type funcDef struct {
	min, max int // max -1 = variadic
	impl     func(c *ctx, args []expr) (Sequence, error)
}

type funcCall struct {
	name string
	fn   funcDef
	args []expr
}

func (f *funcCall) eval(c *ctx) (Sequence, error) { return f.fn.impl(c, f.args) }

var functions map[string]funcDef

func init() {
	functions = map[string]funcDef{
		"true":  {0, 0, func(*ctx, []expr) (Sequence, error) { return boolSeq(true), nil }},
		"false": {0, 0, func(*ctx, []expr) (Sequence, error) { return boolSeq(false), nil }},
		"not": {1, 1, func(c *ctx, a []expr) (Sequence, error) {
			b, err := evalBool(a[0], c)
			return boolSeq(!b), err
		}},
		"boolean": {1, 1, func(c *ctx, a []expr) (Sequence, error) {
			b, err := evalBool(a[0], c)
			return boolSeq(b), err
		}},
		"exists": {1, 1, func(c *ctx, a []expr) (Sequence, error) {
			s, err := a[0].eval(c)
			return boolSeq(len(s) > 0), err
		}},
		"empty": {1, 1, func(c *ctx, a []expr) (Sequence, error) {
			s, err := a[0].eval(c)
			return boolSeq(len(s) == 0), err
		}},
		"count": {1, 1, func(c *ctx, a []expr) (Sequence, error) {
			s, err := a[0].eval(c)
			return intSeq(int64(len(s))), err
		}},
		"position": {0, 0, func(c *ctx, _ []expr) (Sequence, error) {
			if c.pos < 0 {
				return nil, errNeedPosition
			}
			return intSeq(int64(c.pos)), nil
		}},
		"last": {0, 0, func(c *ctx, _ []expr) (Sequence, error) {
			if c.size < 0 {
				return nil, errNeedPosition
			}
			return intSeq(int64(c.size)), nil
		}},
		"current": {0, 0, func(c *ctx, _ []expr) (Sequence, error) {
			if c.current == nil {
				return nil, errorf("XTDE1360", "current() has no value")
			}
			return Sequence{c.current}, nil
		}},
		"sum":     {1, 2, fnSum},
		"avg":     {1, 1, fnAvg},
		"min":     {1, 1, func(c *ctx, a []expr) (Sequence, error) { return fnMinMax(c, a, -1) }},
		"max":     {1, 1, func(c *ctx, a []expr) (Sequence, error) { return fnMinMax(c, a, 1) }},
		"round":   {1, 1, numeric1(roundDouble, Decimal.Round)},
		"abs":     {1, 1, numeric1(math.Abs, Decimal.Abs)},
		"floor":   {1, 1, numeric1(math.Floor, Decimal.Floor)},
		"ceiling": {1, 1, numeric1(math.Ceil, Decimal.Ceiling)},
		"number": {0, 1, func(c *ctx, a []expr) (Sequence, error) {
			s, err := argOrContext(c, a)
			if err != nil {
				return nil, err
			}
			v, ok, err := atomizeOpt(s, "the argument of number()")
			if err != nil {
				return nil, err
			}
			if !ok {
				return Sequence{double(math.NaN())}, nil
			}
			d, err := cast(v, TDouble)
			if err != nil {
				return Sequence{double(math.NaN())}, nil
			}
			return Sequence{d}, nil
		}},
		"string": {0, 1, func(c *ctx, a []expr) (Sequence, error) {
			s, err := argOrContext(c, a)
			if err != nil {
				return nil, err
			}
			switch len(s) {
			case 0:
				return strSeq(""), nil
			case 1:
				return strSeq(stringValue(s[0])), nil
			}
			return nil, errorf("XPTY0004", "A sequence of more than one item is not allowed as the argument of string()")
		}},
		"data": {1, 1, func(c *ctx, a []expr) (Sequence, error) {
			s, err := a[0].eval(c)
			return atomize(s), err
		}},
		"normalize-space": {0, 1, func(c *ctx, a []expr) (Sequence, error) {
			s, err := stringArgOrContext(c, a, "normalize-space()")
			return strSeq(strings.Join(strings.Fields(s), " ")), err
		}},
		"string-length": {0, 1, func(c *ctx, a []expr) (Sequence, error) {
			s, err := stringArgOrContext(c, a, "string-length()")
			return intSeq(int64(utf8.RuneCountInString(s))), err
		}},
		"upper-case": {1, 1, string1(strings.ToUpper)},
		"lower-case": {1, 1, string1(strings.ToLower)},
		"concat": {2, -1, func(c *ctx, a []expr) (Sequence, error) {
			var b strings.Builder
			for i, e := range a {
				s, err := stringArg(c, e, "argument "+itoa(i+1)+" of concat()")
				if err != nil {
					return nil, err
				}
				b.WriteString(s)
			}
			return strSeq(b.String()), nil
		}},
		"string-join": {1, 2, func(c *ctx, a []expr) (Sequence, error) {
			s, err := a[0].eval(c)
			if err != nil {
				return nil, err
			}
			sep := ""
			if len(a) == 2 {
				if sep, err = stringArg(c, a[1], "separator of string-join()"); err != nil {
					return nil, err
				}
			}
			parts := make([]string, 0, len(s))
			for _, it := range atomize(s) {
				parts = append(parts, it.(Atomic).String())
			}
			return strSeq(strings.Join(parts, sep)), nil
		}},
		"contains":    {2, 2, string2(func(a, b string) Item { return boolean(strings.Contains(a, b)) })},
		"starts-with": {2, 2, string2(func(a, b string) Item { return boolean(strings.HasPrefix(a, b)) })},
		"ends-with":   {2, 2, string2(func(a, b string) Item { return boolean(strings.HasSuffix(a, b)) })},
		"substring-after": {2, 2, string2(func(a, b string) Item {
			if _, after, ok := strings.Cut(a, b); ok {
				return str(after)
			}
			return str("")
		})},
		"substring-before": {2, 2, string2(func(a, b string) Item {
			if before, _, ok := strings.Cut(a, b); ok {
				return str(before)
			}
			return str("")
		})},
		"substring": {2, 3, fnSubstring},
		"translate": {3, 3, func(c *ctx, a []expr) (Sequence, error) {
			s, err := stringArg(c, a[0], "argument 1 of translate()")
			if err != nil {
				return nil, err
			}
			from, err := stringArg(c, a[1], "argument 2 of translate()")
			if err != nil {
				return nil, err
			}
			to, err := stringArg(c, a[2], "argument 3 of translate()")
			if err != nil {
				return nil, err
			}
			fr, tr := []rune(from), []rune(to)
			var b strings.Builder
			for _, r := range s {
				i := -1
				for j, f := range fr {
					if f == r {
						i = j
						break
					}
				}
				switch {
				case i < 0:
					b.WriteRune(r)
				case i < len(tr):
					b.WriteRune(tr[i])
				}
			}
			return strSeq(b.String()), nil
		}},
		"matches":              {2, 3, fnMatches},
		"replace":              {3, 4, fnReplace},
		"tokenize":             {2, 3, fnTokenize},
		"format-dateTime":      {2, 2, fnFormatDateTime},
		"string-to-codepoints": {1, 1, fnStringToCodepoints},
		"codepoints-to-string": {1, 1, fnCodepointsToString},
		"base-uri":             {0, 1, fnBaseURI},
		"current-dateTime":     {0, 0, fnCurrentDateTime},
		"current-date":         {0, 0, fnCurrentDate},
		"name": {0, 1, nodeName(func(n *xmltree.Node) string {
			if n.Kind == xmltree.ElementNode || n.Kind == xmltree.AttributeNode || n.Kind == xmltree.PINode {
				return n.Name()
			}
			return ""
		})},
		"local-name": {0, 1, nodeName(func(n *xmltree.Node) string {
			if n.Kind == xmltree.ElementNode || n.Kind == xmltree.AttributeNode || n.Kind == xmltree.PINode {
				return n.Local
			}
			return ""
		})},
		"namespace-uri": {0, 1, nodeName(func(n *xmltree.Node) string { return n.Space })},
		"root": {0, 1, func(c *ctx, a []expr) (Sequence, error) {
			n, err := nodeArgOrContext(c, a)
			if err != nil || n == nil {
				return nil, err
			}
			for n.Parent != nil {
				n = n.Parent
			}
			return Sequence{n}, nil
		}},
		"document": {1, 2, fnDocument},
		"doc":      {1, 1, fnDocument},
		"document-uri": {0, 1, func(c *ctx, a []expr) (Sequence, error) {
			n, err := nodeArgOrContext(c, a)
			if err != nil || n == nil || n.Kind != xmltree.DocumentNode || n.Doc.URI == "" {
				return nil, err
			}
			return Sequence{Atomic{T: TAnyURI, S: n.Doc.URI}}, nil
		}},
		"distinct-values": {1, 1, func(c *ctx, a []expr) (Sequence, error) {
			s, err := a[0].eval(c)
			if err != nil {
				return nil, err
			}
			var out Sequence
		outer:
			for _, it := range atomize(s) {
				v := it.(Atomic)
				if v.T == TUntyped {
					v = str(v.S)
				}
				for _, o := range out {
					if cmp, err := compareAtomic(v, o.(Atomic)); err == nil && cmp == 0 {
						continue outer
					}
				}
				out = append(out, v)
			}
			return out, nil
		}},
		"index-of": {2, 2, func(c *ctx, a []expr) (Sequence, error) {
			s, err := a[0].eval(c)
			if err != nil {
				return nil, err
			}
			k, ok, err := evalAtomicOpt(a[1], c, "argument 2 of index-of()")
			if err != nil || !ok {
				return nil, err
			}
			if k.T == TUntyped {
				k = str(k.S)
			}
			var out Sequence
			for i, it := range atomize(s) {
				v := it.(Atomic)
				if v.T == TUntyped {
					v = str(v.S)
				}
				if cmp, err := compareAtomic(v, k); err == nil && cmp == 0 {
					out = append(out, integer(int64(i+1)))
				}
			}
			return out, nil
		}},
		"reverse": {1, 1, func(c *ctx, a []expr) (Sequence, error) {
			s, err := a[0].eval(c)
			out := make(Sequence, len(s))
			for i, it := range s {
				out[len(s)-1-i] = it
			}
			return out, err
		}},
		"subsequence": {2, 3, func(c *ctx, a []expr) (Sequence, error) {
			s, err := a[0].eval(c)
			if err != nil {
				return nil, err
			}
			start, err := doubleArg(c, a[1])
			if err != nil {
				return nil, err
			}
			length := math.Inf(1)
			if len(a) == 3 {
				if length, err = doubleArg(c, a[2]); err != nil {
					return nil, err
				}
			}
			from, to := roundDouble(start), roundDouble(start)+roundDouble(length)
			var out Sequence
			for i, it := range s {
				p := float64(i + 1)
				if p >= from && p < to {
					out = append(out, it)
				}
			}
			return out, nil
		}},
		"exactly-one": {1, 1, cardinality(1, 1, "FORG0005")},
		"zero-or-one": {1, 1, cardinality(0, 1, "FORG0003")},
		"one-or-more": {1, 1, cardinality(1, -1, "FORG0004")},
	}
}

func itoa(i int) string { return Atomic{T: TInteger, D: decFromInt64(int64(i))}.String() }

func cardinality(min, max int, code string) func(c *ctx, a []expr) (Sequence, error) {
	return func(c *ctx, a []expr) (Sequence, error) {
		s, err := a[0].eval(c)
		if err != nil {
			return nil, err
		}
		if len(s) < min || max >= 0 && len(s) > max {
			return nil, errorf(code, "wrong number of items: %d", len(s))
		}
		return s, nil
	}
}

func argOrContext(c *ctx, a []expr) (Sequence, error) {
	if len(a) == 0 {
		if c.item == nil {
			return nil, errorf("XPDY0002", "The context item is absent")
		}
		return Sequence{c.item}, nil
	}
	return a[0].eval(c)
}

// stringArg evaluates an xs:string? argument ("" for the empty sequence).
func stringArg(c *ctx, e expr, what string) (string, error) {
	v, ok, err := evalAtomicOpt(e, c, what)
	if err != nil || !ok {
		return "", err
	}
	return v.String(), nil
}

func stringArgOrContext(c *ctx, a []expr, fn string) (string, error) {
	if len(a) == 0 {
		if c.item == nil {
			return "", errorf("XPDY0002", "The context item for %s is absent", fn)
		}
		return stringValue(c.item), nil
	}
	return stringArg(c, a[0], "the argument of "+fn)
}

func string1(f func(string) string) func(c *ctx, a []expr) (Sequence, error) {
	return func(c *ctx, a []expr) (Sequence, error) {
		s, err := stringArg(c, a[0], "the argument of a string function")
		return strSeq(f(s)), err
	}
}

func string2(f func(a, b string) Item) func(c *ctx, a []expr) (Sequence, error) {
	return func(c *ctx, a []expr) (Sequence, error) {
		x, err := stringArg(c, a[0], "argument 1 of a string function")
		if err != nil {
			return nil, err
		}
		y, err := stringArg(c, a[1], "argument 2 of a string function")
		if err != nil {
			return nil, err
		}
		return Sequence{f(x, y)}, nil
	}
}

func nodeArgOrContext(c *ctx, a []expr) (*xmltree.Node, error) {
	s, err := argOrContext(c, a)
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
		return nil, errorf("XPTY0004", "Required item type is node(), supplied value is an atomic value")
	}
	return nil, errorf("XPTY0004", "A sequence of more than one item is not allowed where a node is expected")
}

func nodeName(f func(*xmltree.Node) string) func(c *ctx, a []expr) (Sequence, error) {
	return func(c *ctx, a []expr) (Sequence, error) {
		n, err := nodeArgOrContext(c, a)
		if err != nil {
			return nil, err
		}
		if n == nil {
			return strSeq(""), nil
		}
		return strSeq(f(n)), nil
	}
}

func doubleArg(c *ctx, e expr) (float64, error) {
	v, ok, err := evalAtomicOpt(e, c, "a numeric argument")
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, errorf("XPTY0004", "An empty sequence is not allowed as a numeric argument")
	}
	d, err := cast(v, TDouble)
	return d.F, err
}

// roundDouble rounds half toward positive infinity like Java's Math.round.
func roundDouble(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) || math.Abs(x) >= 1<<52 {
		return x
	}
	f := math.Floor(x)
	if x-f >= 0.5 {
		f++
	}
	if f == 0 && math.Signbit(x) {
		return math.Copysign(0, -1)
	}
	return f
}

func numeric1(fd func(float64) float64, fdec func(Decimal) Decimal) func(c *ctx, a []expr) (Sequence, error) {
	return func(c *ctx, a []expr) (Sequence, error) {
		v, ok, err := evalAtomicOpt(a[0], c, "the argument of a numeric function")
		if err != nil || !ok {
			return nil, err
		}
		if v, err = toNumeric(v); err != nil {
			return nil, err
		}
		if v.T == TDouble {
			return Sequence{double(fd(v.F))}, nil
		}
		return Sequence{Atomic{T: v.T, D: fdec(v.D)}}, nil
	}
}

func fnSum(c *ctx, a []expr) (Sequence, error) {
	s, err := a[0].eval(c)
	if err != nil {
		return nil, err
	}
	vals := atomize(s)
	if len(vals) == 0 {
		if len(a) == 2 {
			return a[1].eval(c)
		}
		return intSeq(0), nil
	}
	acc, err := toNumeric(vals[0].(Atomic))
	if err != nil {
		return nil, errorf("FORG0006", "Input to sum() contains a value that is neither numeric nor untyped: %v", err)
	}
	for _, it := range vals[1:] {
		v, err := toNumeric(it.(Atomic))
		if err != nil {
			return nil, errorf("FORG0006", "Input to sum() contains a value that is neither numeric nor untyped: %v", err)
		}
		if acc, err = arithmetic("+", acc, v); err != nil {
			return nil, err
		}
	}
	return Sequence{acc}, nil
}

func fnAvg(c *ctx, a []expr) (Sequence, error) {
	s, err := fnSum(c, a)
	if err != nil {
		return nil, err
	}
	all, _ := a[0].eval(c)
	if len(all) == 0 {
		return nil, nil
	}
	r, err := arithmetic("div", s[0].(Atomic), integer(int64(len(all))))
	if err != nil {
		return nil, err
	}
	return Sequence{r}, nil
}

func fnMinMax(c *ctx, a []expr, want int) (Sequence, error) {
	s, err := a[0].eval(c)
	if err != nil {
		return nil, err
	}
	var best Atomic
	found := false
	for _, it := range atomize(s) {
		v := it.(Atomic)
		if v.T == TUntyped {
			if v, err = cast(v, TDouble); err != nil {
				return nil, err
			}
		}
		if !found {
			best, found = v, true
			continue
		}
		cmp, err := compareAtomic(v, best)
		if err != nil {
			return nil, errorf("FORG0006", "Cannot compare values in min()/max()")
		}
		if cmp == 2 {
			return Sequence{double(math.NaN())}, nil
		}
		if cmp == want {
			best = v
		}
	}
	if !found {
		return nil, nil
	}
	return Sequence{best}, nil
}

func fnSubstring(c *ctx, a []expr) (Sequence, error) {
	s, err := stringArg(c, a[0], "argument 1 of substring()")
	if err != nil {
		return nil, err
	}
	start, err := doubleArg(c, a[1])
	if err != nil {
		return nil, err
	}
	from := roundDouble(start)
	to := math.Inf(1)
	if len(a) == 3 {
		l, err := doubleArg(c, a[2])
		if err != nil {
			return nil, err
		}
		to = from + roundDouble(l)
	}
	var b strings.Builder
	p := 1.0
	for _, r := range s {
		if p >= from && p < to {
			b.WriteRune(r)
		}
		p++
	}
	return strSeq(b.String()), nil
}

var regexCache sync.Map

// compileRegex translates an XML Schema / XPath regex with flags to Go.
func compileRegex(pattern, flags string) (*regexp.Regexp, error) {
	key := flags + "\x00" + pattern
	if re, ok := regexCache.Load(key); ok {
		return re.(*regexp.Regexp), nil
	}
	goFlags := ""
	for _, f := range flags {
		switch f {
		case 's', 'm', 'i':
			goFlags += string(f)
		case 'x':
			pattern = stripRegexWhitespace(pattern)
		default:
			return nil, errorf("FORX0001", "Invalid regular expression flag %q", f)
		}
	}
	src := pattern
	if goFlags != "" {
		src = "(?" + goFlags + ")" + pattern
	}
	re, err := regexp.Compile(src)
	if err != nil {
		return nil, errorf("FORX0002", "Invalid regular expression %q: %v", pattern, err)
	}
	regexCache.Store(key, re)
	return re, nil
}

func stripRegexWhitespace(p string) string {
	var b strings.Builder
	inClass := false
	for _, r := range p {
		switch {
		case r == '[':
			inClass = true
		case r == ']':
			inClass = false
		case !inClass && (r == ' ' || r == '\t' || r == '\n' || r == '\r'):
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func regexArgs(c *ctx, a []expr, flagsAt int) (string, *regexp.Regexp, error) {
	s, err := stringArg(c, a[0], "argument 1 of a regex function")
	if err != nil {
		return "", nil, err
	}
	pat, err := stringArg(c, a[1], "the pattern of a regex function")
	if err != nil {
		return "", nil, err
	}
	flags := ""
	if len(a) > flagsAt {
		if flags, err = stringArg(c, a[flagsAt], "the flags of a regex function"); err != nil {
			return "", nil, err
		}
	}
	re, err := compileRegex(pat, flags)
	return s, re, err
}

func fnMatches(c *ctx, a []expr) (Sequence, error) {
	s, re, err := regexArgs(c, a, 2)
	if err != nil {
		return nil, err
	}
	return boolSeq(re.MatchString(s)), nil
}

func fnReplace(c *ctx, a []expr) (Sequence, error) {
	s, re, err := regexArgs(c, a, 3)
	if err != nil {
		return nil, err
	}
	rep, err := stringArg(c, a[2], "the replacement of replace()")
	if err != nil {
		return nil, err
	}
	// XPath uses $1 and \$; Go uses ${1} and $$
	var b strings.Builder
	for i := 0; i < len(rep); i++ {
		switch {
		case rep[i] == '\\' && i+1 < len(rep):
			i++
			if rep[i] == '$' {
				b.WriteString("$$")
			} else {
				b.WriteByte(rep[i])
			}
		case rep[i] == '$':
			j := i + 1
			for j < len(rep) && rep[j] >= '0' && rep[j] <= '9' {
				j++
			}
			b.WriteString("${" + rep[i+1:j] + "}")
			i = j - 1
		default:
			b.WriteByte(rep[i])
		}
	}
	return strSeq(re.ReplaceAllString(s, b.String())), nil
}

func fnTokenize(c *ctx, a []expr) (Sequence, error) {
	s, re, err := regexArgs(c, a, 2)
	if err != nil {
		return nil, err
	}
	if s == "" {
		return nil, nil
	}
	var out Sequence
	for _, part := range re.Split(s, -1) {
		out = append(out, str(part))
	}
	return out, nil
}

func fnDocument(c *ctx, a []expr) (Sequence, error) {
	s, err := a[0].eval(c)
	if err != nil {
		return nil, err
	}
	if c.env.Document == nil {
		return nil, errorf("FODC0002", "document() is not available")
	}
	var nodes []*xmltree.Node
	for _, it := range atomize(s) {
		doc, err := c.env.Document(it.(Atomic).String())
		if err != nil {
			return nil, errorf("FODC0002", "%v", err)
		}
		nodes = append(nodes, doc.Root)
	}
	return toSeq(sortNodes(nodes)), nil
}
