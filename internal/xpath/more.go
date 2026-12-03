package xpath

import (
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

// varName expands a prefixed variable name to {uri}local, so that it equals
// the expanded name an XSLT declaration binds; unprefixed names stay as
// they are.
func (p *parser) varName(lex string) string {
	prefix, local, ok := strings.Cut(lex, ":")
	if !ok {
		return lex
	}
	if uri, err := p.resolvePrefix(prefix); err == nil && uri != "" {
		return "{" + uri + "}" + local
	}
	return lex
}

var dateRe = regexp.MustCompile(`^-?\d{4,}-\d\d-\d\d(Z|[+-]\d\d:\d\d)?$`)

// parseDate makes an xs:date; F holds the start of the day in seconds (UTC
// for dates without timezone), S the lexical form.
func parseDate(s string) (Atomic, error) {
	s = strings.TrimSpace(s)
	if !dateRe.MatchString(s) {
		return Atomic{}, errorf("FORG0001", "Invalid date %q", s)
	}
	layout := "2006-01-02"
	switch {
	case strings.HasSuffix(s, "Z"):
		layout += "Z07:00"
	case len(s) > 10 && (s[len(s)-6] == '+' || s[len(s)-6] == '-'):
		layout += "-07:00"
	}
	t, err := time.Parse(layout, s)
	if err != nil {
		return Atomic{}, errorf("FORG0001", "Invalid date %q", s)
	}
	return Atomic{T: TDate, S: s, F: float64(t.Unix())}, nil
}

func fnStringToCodepoints(c *ctx, a []expr) (Sequence, error) {
	s, err := stringArg(c, a[0], "the argument of string-to-codepoints()")
	if err != nil {
		return nil, err
	}
	var out Sequence
	for _, r := range s {
		out = append(out, integer(int64(r)))
	}
	return out, nil
}

func fnCodepointsToString(c *ctx, a []expr) (Sequence, error) {
	s, err := a[0].eval(c)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	for _, it := range atomize(s) {
		v, err := cast(it.(Atomic), TInteger)
		if err != nil {
			return nil, err
		}
		b.WriteRune(rune(v.D.Float()))
	}
	return strSeq(b.String()), nil
}

func fnBaseURI(c *ctx, a []expr) (Sequence, error) {
	n, err := nodeArgOrContext(c, a)
	if err != nil || n == nil || n.Doc == nil || n.Doc.URI == "" {
		return nil, err
	}
	return Sequence{Atomic{T: TAnyURI, S: n.Doc.URI}}, nil
}

// fnCurrentDateTime returns the time as a string (xs:dateTime is not
// implemented as a type; it is only ever output).
func fnCurrentDateTime(*ctx, []expr) (Sequence, error) {
	return strSeq(time.Now().Format(time.RFC3339Nano)), nil
}

func fnCurrentDate(*ctx, []expr) (Sequence, error) {
	return Sequence{Atomic{T: TDate, S: time.Now().Format("2006-01-02-07:00"), F: float64(time.Now().Truncate(24 * time.Hour).Unix())}}, nil
}

// docCall is fn:document/fn:doc with relative references resolved against
// the static base URI of the expression.
type docCall struct {
	base string
	args []expr
}

func (d *docCall) eval(c *ctx) (Sequence, error) {
	s, err := d.args[0].eval(c)
	if err != nil {
		return nil, err
	}
	if c.env.Document == nil {
		return nil, errorf("FODC0002", "document() is not available")
	}
	var nodes []*xmltree.Node
	for _, it := range atomize(s) {
		uri := it.(Atomic).String()
		if !strings.Contains(uri, ":") && !strings.HasPrefix(uri, "/") {
			uri = path.Join(path.Dir(d.base), uri)
		}
		doc, err := c.env.Document(uri)
		if err != nil {
			return nil, errorf("FODC0002", "%v", err)
		}
		nodes = append(nodes, doc.Root)
	}
	return toSeq(sortNodes(nodes)), nil
}
