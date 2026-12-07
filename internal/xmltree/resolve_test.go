package xmltree

import "testing"

func TestResolve(t *testing.T) {
	const src = `<?xml version="1.0"?>
<r:Inv xmlns:r="urn:r" xmlns:c="urn:c">
  <c:Line><c:ID>1</c:ID></c:Line>
  <c:Line>
    <c:ID>2</c:ID>
    <c:Amount currencyID="EUR">5</c:Amount>
  </c:Line>
</r:Inv>`
	doc, err := Parse([]byte(src), "")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		loc  string
		line int
	}{
		{"/Q{urn:r}Inv[1]/Q{urn:c}Line[2]/Q{urn:c}Amount[1]", 6},
		{"/*:Inv[namespace-uri()='urn:r'][1]/*:Line[namespace-uri()='urn:c'][2]/*:ID[namespace-uri()='urn:c'][1]", 5},
		{"/r:Inv/c:Line[2]/c:ID", 5},                    // full-path-2: [1] left out
		{"/r:Inv/c:Line[2]/c:Amount[1]", 6},             // full-path-3
		{"/r:Inv/c:Line[2]/c:Amount[1]/@currencyID", 6}, // attribute: its element
		{"/r:Inv/c:Line[2]/c:Missing[1]", 4},            // deepest match
		{"/r:Inv/c:Line[1]/c:ID[1]/text()", 3},          // text(): its element
		{"/Q{urn:r}Inv[1]/Q{urn:c}Line[1]", 3},
	} {
		n := doc.Resolve(c.loc)
		if n == nil {
			t.Errorf("%s: not found", c.loc)
			continue
		}
		if n.Line != c.line {
			t.Errorf("%s: line %d, want %d", c.loc, n.Line, c.line)
		}
	}
	for _, loc := range []string{"", "x", "/other", "/Q{urn:x}Inv[1]"} {
		if n := doc.Resolve(loc); n != nil {
			t.Errorf("%q: got line %d, want nil", loc, n.Line)
		}
	}
}
