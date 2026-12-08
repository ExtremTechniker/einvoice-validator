package main

import (
	"bufio"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

// Page content specific to one structural rule (UBL-CR, UBL-SR, CII-SR, …):
// an XML example of the element concerned, the ZUGFeRD field it belongs to
// (CII) and the key of the parent element for "related rules". Without it
// the hundreds of template pages would differ only in the element name.

var (
	predicateRe = regexp.MustCompile(`\[[^\]]*\]`)
	qnameRe     = regexp.MustCompile(`^@?[A-Za-z][A-Za-z0-9]*:[A-Za-z][A-Za-z0-9]*$|^@[A-Za-z][A-Za-z0-9]*$`)
	// an ID in fields.tsv: the term, optionally with the number of a part of
	// it (BT-147-00 group element, BT-147-01 sub-element, BT-X-6-000 …)
	fieldIDRe = regexp.MustCompile(`^((?:BT|BG)-(?:DEX-|X-)?\d+)(?:-(\d+))?$`)
	// "count(a/b) <= 1", "(count(a) = 1)": the element a cardinality rule counts
	countTestRe = regexp.MustCompile(`^\(?\s*count\(([A-Za-z][A-Za-z0-9:/@]*(?:\[[^\]]*\])?(?:/[A-Za-z][A-Za-z0-9:/@]*)?)\)\s*(?:<=|=)\s*1\s*\)?$`)
)

// fieldIndex holds the ZUGFeRD fields from fields.tsv (ID, name, XPath),
// keyed by XPath with predicates removed.
type fieldIndex struct {
	terms map[string][]Term // the terms the element at this path is
	known map[string]bool   // every path in the table
	en    map[string]bool   // paths used by an EN 16931 term (any part of it)
}

// loadFields reads fields.tsv. Lines with a part number are not always the
// term itself: "-00"/"-000" is the element wrapping the term (BT-42-00 the
// telephone element of BT-42), but FeRD also gives broad group elements the
// ID of their first child (BT-10-00 "Grouping of contract information" is
// ApplicableHeaderTradeAgreement, not the buyer reference); those are
// skipped. Other parts (BT-147-01, BT-2-0 @format) belong to the term only
// for EXTENDED fields (BT-X-…), where every part is in the profile EXTENDED.
func loadFields(fsys fs.FS, file string) (*fieldIndex, error) {
	f, err := fsys.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	type line struct{ base, part, name, path string }
	var lines []line
	names := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if strings.HasPrefix(sc.Text(), "#") {
			continue
		}
		cols := strings.Split(sc.Text(), "\t")
		if len(cols) < 3 {
			continue
		}
		m := fieldIDRe.FindStringSubmatch(cols[0])
		if m == nil || m[1] == "BG-0" { // BG-0: the document root, not an EN 16931 term
			continue
		}
		l := line{m[1], m[2], cols[1], predicateRe.ReplaceAllString(cols[2], "")}
		if l.part == "" {
			names[l.base] = l.name
		}
		lines = append(lines, l)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	idx := &fieldIndex{terms: map[string][]Term{}, known: map[string]bool{}, en: map[string]bool{}}
	for _, l := range lines {
		idx.known[l.path] = true
		ext := isExtended(l.base)
		if !ext {
			idx.en[l.path] = true
		}
		wrapper := len(l.part) >= 2 && strings.Trim(l.part, "0") == ""
		switch {
		case l.part == "":
		case wrapper && strings.HasPrefix(l.name, "Grouping of"):
			continue
		case !wrapper && !ext:
			continue
		}
		t := Term{l.base, l.name}
		if n, ok := names[l.base]; ok {
			t.Name = strings.TrimSuffix(n, ", value")
		}
		if !containsTerm(idx.terms[l.path], t.ID) {
			idx.terms[l.path] = append(idx.terms[l.path], t)
		}
	}
	return idx, nil
}

func isExtended(id string) bool {
	return strings.HasPrefix(id, "BT-X-") || strings.HasPrefix(id, "BG-X-")
}

func containsTerm(ts []Term, id string) bool {
	for _, t := range ts {
		if t.ID == id {
			return true
		}
	}
	return false
}

// ciiFields returns the terms of the element itself and, if it has none,
// of its nearest ancestor that has one; known reports whether the element
// appears in the table at all (as a term or a part of one).
func ciiFields(full string, idx *fieldIndex) (own, ancestor []Term, known bool) {
	full = predicateRe.ReplaceAllString(full, "")
	if full == "" {
		return nil, nil, false
	}
	known = idx.known[full]
	if t := idx.terms[full]; len(t) > 0 {
		return t, nil, known
	}
	for p := full; strings.Contains(p, "/"); {
		p = p[:strings.LastIndex(p, "/")]
		if t := idx.terms[p]; len(t) > 0 {
			return nil, t, known
		}
	}
	return nil, nil, known
}

// fieldNote explains, for a CII element that EN 16931 does not use, where it
// belongs in ZUGFeRD: an EXTENDED field (BT-X-…), or below which field.
// enUsed: an EN 16931 term uses the element too (then nothing is said).
func fieldNote(own, ancestor []Term, known, enUsed bool) string {
	var ext []string
	for _, t := range own {
		if !isExtended(t.ID) {
			return "" // an EN 16931 field: the rule text says enough
		}
		ext = append(ext, fmt.Sprintf("%s (%s)", t.ID, t.Name))
	}
	switch {
	case len(ext) > 0 && !enUsed:
		return fmt.Sprintf("In ZUGFeRD/Factur-X ist das Element ein Feld des Profils EXTENDED: %s. Die Profile EN 16931 und BASIC sehen es nicht vor; wer das Feld wirklich braucht, stellt die Rechnung im Profil EXTENDED aus, sofern der Empfänger das annimmt. In einer XRechnung ist EXTENDED nicht zulässig, dort muss das Element weg.", strings.Join(ext, ", "))
	case len(own) == 0 && len(ancestor) > 0 && !known:
		var in []string
		for _, t := range ancestor {
			in = append(in, fmt.Sprintf("%s (%s)", t.ID, t.Name))
		}
		return fmt.Sprintf("Das Element liegt innerhalb von %s, gehört aber selbst zu keinem Feld der EN 16931 und auch nicht zum Profil EXTENDED von ZUGFeRD.", strings.Join(in, " bzw. "))
	}
	return ""
}

// targetPath is the path of the element a structural rule is about: for
// "not(a/b)" the element that should not be present, for "count(a) <= 1"
// the element counted; "" for other tests.
func targetPath(contexts, tests []string) string {
	if len(contexts) == 0 || len(tests) == 0 {
		return ""
	}
	ctx := contexts[0]
	if i := strings.LastIndex(ctx, "|"); i >= 0 {
		ctx = strings.TrimSpace(ctx[i+1:])
	}
	if m := notTestRe.FindStringSubmatch(tests[0]); m != nil {
		return strings.TrimRight(ctx, "/") + "/" + m[1]
	}
	if m := countTestRe.FindStringSubmatch(tests[0]); m != nil {
		return strings.TrimRight(ctx, "/") + "/" + m[1]
	}
	return ""
}

// xmlExample renders the element that should not be present, nested in its
// parent elements, as a Markdown code block; "" if the path is unusual.
func xmlExample(contexts, tests []string) string {
	if len(contexts) == 0 || len(tests) == 0 {
		return ""
	}
	m := notTestRe.FindStringSubmatch(tests[0])
	if m == nil {
		return ""
	}
	ctx := contexts[0]
	var root string
	if i := strings.LastIndex(ctx, "|"); i >= 0 { // "/ubl:Invoice | /cn:CreditNote": the document root
		root = "Invoice"
	} else {
		steps := strings.Split(strings.Trim(ctx, "/"), "/")
		root = steps[len(steps)-1]
	}
	if !qnameRe.MatchString(root) && root != "Invoice" {
		return ""
	}
	steps := strings.Split(m[1], "/")
	for _, s := range steps {
		if !qnameRe.MatchString(s) {
			return ""
		}
	}
	attr := ""
	if last := steps[len(steps)-1]; strings.HasPrefix(last, "@") {
		attr = last[1:]
		steps = steps[:len(steps)-1]
	}
	if len(steps) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("```xml\n")
	if root == "Invoice" {
		b.WriteString("<Invoice …>\n")
	} else {
		fmt.Fprintf(&b, "<%s>\n", root)
	}
	ind := "  "
	for i, s := range steps {
		last := i == len(steps)-1
		switch {
		case last && attr != "":
			fmt.Fprintf(&b, "%s<%s %s=\"…\">…</%s>  <!-- Attribut %s entfernen -->\n", ind, s, attr, s, attr)
		case last:
			fmt.Fprintf(&b, "%s<%s>…</%s>  <!-- entfernen -->\n", ind, s, s)
		default:
			fmt.Fprintf(&b, "%s<%s>\n", ind, s)
			ind += "  "
		}
	}
	for i := len(steps) - 2; i >= 0; i-- {
		ind = ind[2:]
		fmt.Fprintf(&b, "%s</%s>\n", ind, steps[i])
	}
	if root == "Invoice" {
		b.WriteString("</Invoice>\n")
	} else {
		fmt.Fprintf(&b, "</%s>\n", root)
	}
	b.WriteString("```")
	return b.String()
}

// parentKey identifies the parent element of the element a structural rule
// is about, for "related rules" (other rules on the same element group). For
// tests on several elements it is the rule context.
func parentKey(contexts, tests []string) string {
	full := predicateRe.ReplaceAllString(targetPath(contexts, tests), "")
	if full == "" {
		full, _ = elementPath(contexts, nil)
		return predicateRe.ReplaceAllString(full, "")
	}
	if i := strings.LastIndex(full, "/"); i > 0 {
		return full[:i]
	}
	return ""
}
