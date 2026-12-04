package xmltree

import (
	"strings"
	"testing"
	"time"
)

// positions lists line and column of every element in document order.
func positions(t *testing.T, data string) [][2]int {
	t.Helper()
	doc, err := Parse([]byte(data), "")
	if err != nil {
		t.Fatal(err)
	}
	var out [][2]int
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, c := range n.ChildElements() {
			out = append(out, [2]int{c.Line, c.Col})
			walk(c)
		}
	}
	walk(doc.Root)
	return out
}

// Columns count characters, not bytes: multi-byte characters give the same
// columns as ASCII ones, also far into a long line and on later lines.
func TestColumnsInCharacters(t *testing.T) {
	doc := "<r><a x=\"äöü\">äöü</a><b>€€</b>\n  <c>ö</c><d/>" + strings.Repeat("<e>€</e>", 50) + "</r>"
	ascii := strings.NewReplacer("ä", "a", "ö", "o", "ü", "u", "€", "E").Replace(doc)
	got, want := positions(t, doc), positions(t, ascii)
	if len(got) != len(want) {
		t.Fatalf("%d elements, want %d", len(got), len(want))
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("element %d: line/col %v, want %v", i, got[i], want[i])
		}
	}
}

// A document on a single line (minified XML) parses in linear time; the
// column computation used to rescan the line for every token.
func TestSingleLineDocumentIsFast(t *testing.T) {
	if testing.Short() {
		t.Skip("timing test")
	}
	data := "<r>" + strings.Repeat("<a x=\"ä\">v</a>", 200_000) + "</r>"
	start := time.Now()
	got := positions(t, data)
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("parsing %d bytes on one line took %v", len(data), d)
	}
	want := positions(t, strings.ReplaceAll(data, "ä", "a"))
	if got[len(got)-1] != want[len(want)-1] {
		t.Errorf("last element at %v, want %v", got[len(got)-1], want[len(want)-1])
	}
}

func TestUTF16BOM(t *testing.T) {
	if !HasUTF16BOM([]byte{0xFF, 0xFE, '<', 0}) || !HasUTF16BOM([]byte{0xFE, 0xFF, 0, '<'}) || HasUTF16BOM([]byte("<r/>")) {
		t.Error("HasUTF16BOM")
	}
	out, err := DecodeBOM([]byte{0xFF, 0xFE, '<', 0, 'r', 0, '/', 0, '>', 0})
	if err != nil || string(out) != "<r/>" {
		t.Errorf("DecodeBOM: %q, %v", out, err)
	}
}
