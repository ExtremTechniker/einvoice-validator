package invoice

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/fields"
	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

// Origin is where a field of Data comes from in the XML: the element's
// first and last line, its path and the business term (BT/BG) it is.
type Origin struct {
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
	Path    string `json:"path"`
	Term    string `json:"bt,omitempty"`

	node *xmltree.Node
}

// Origins maps a field of Data to its origin. Keys follow the JSON names:
// "number", "seller.name", "totals.gross", "lines.2.amount", "notes.0";
// a group (party, invoice line, VAT entry, allowance or charge, attachment)
// has its prefix as key ("seller", "lines.2"). Fields the document lacks
// have no entry.
type Origins map[string]Origin

// reader reads Data and, if o is not nil, notes the origins.
type reader struct {
	o     Origins
	paths pather
}

func (r *reader) note(key string, n *xmltree.Node) {
	if r.o == nil || n == nil || key == "" {
		return
	}
	end := n.EndLine
	if end < n.Line {
		end = n.Line
	}
	r.o[key] = Origin{Line: n.Line, EndLine: end, Path: r.paths.path(n), Term: termOf(key, r.o), node: n}
}

// group notes the element of a group; key ends with '.'.
func (r *reader) group(key string, n *xmltree.Node) {
	r.note(strings.TrimSuffix(key, "."), n)
}

func (r *reader) rename(from, to string) {
	if r.o == nil {
		return
	}
	if o, ok := r.o[from]; ok {
		delete(r.o, from)
		o.Term = termOf(to, r.o)
		r.o[to] = o
	}
}

// terms gives the business term of a key; '#' stands for an index.
var terms = map[string]string{
	"number": "BT-1", "issue_date": "BT-2", "type_code": "BT-3", "currency": "BT-5",
	"due_date": "BT-9", "buyer_reference": "BT-10", "project_reference": "BT-11",
	"contract_reference": "BT-12", "order_reference": "BT-13", "payment.terms": "BT-20",
	"notes": "BT-22", "notes.#": "BT-22", "preceding_invoice": "BT-25",
	"delivery_date": "BT-72", "period_start": "BT-73", "period_end": "BT-74",

	"seller": "BG-4", "seller.name": "BT-27", "seller.trading_name": "BT-28",
	"seller.vat_id": "BT-31", "seller.tax_number": "BT-32", "seller.electronic_address": "BT-34",
	"seller.street": "BT-35", "seller.additional_street": "BT-36", "seller.additional_street.#": "BT-36", "seller.city": "BT-37",
	"seller.postcode": "BT-38", "seller.country": "BT-40", "seller.contact_name": "BT-41",
	"seller.contact_phone": "BT-42", "seller.contact_email": "BT-43",

	"buyer": "BG-7", "buyer.name": "BT-44", "buyer.trading_name": "BT-45",
	"buyer.vat_id": "BT-48", "buyer.electronic_address": "BT-49",
	"buyer.street": "BT-50", "buyer.additional_street": "BT-51", "buyer.additional_street.#": "BT-51", "buyer.city": "BT-52",
	"buyer.postcode": "BT-53", "buyer.country": "BT-55", "buyer.contact_name": "BT-56",
	"buyer.contact_phone": "BT-57", "buyer.contact_email": "BT-58",

	"payment.means_code": "BT-81", "payment.means_text": "BT-82", "payment.reference": "BT-83",
	"payment.iban": "BT-84", "payment.account_name": "BT-85", "payment.bic": "BT-86",
	"payment.mandate_id": "BT-89", "payment.debited_iban": "BT-91",

	"allowance": "BG-20", "allowance.amount": "BT-92", "allowance.base_amount": "BT-93",
	"allowance.percent": "BT-94", "allowance.vat_category": "BT-95", "allowance.vat_rate": "BT-96",
	"allowance.reason": "BT-97",
	"charge":           "BG-21", "charge.amount": "BT-99", "charge.base_amount": "BT-100",
	"charge.percent": "BT-101", "charge.vat_category": "BT-102", "charge.vat_rate": "BT-103",
	"charge.reason": "BT-104",

	"totals.lines": "BT-106", "totals.allowances": "BT-107", "totals.charges": "BT-108",
	"totals.net": "BT-109", "totals.vat": "BT-110", "totals.gross": "BT-112",
	"totals.prepaid": "BT-113", "totals.rounding": "BT-114", "totals.due": "BT-115",

	"vat.#": "BG-23", "vat.#.base": "BT-116", "vat.#.amount": "BT-117", "vat.#.category": "BT-118",
	"vat.#.rate": "BT-119", "vat.#.exemption_reason": "BT-120",

	"attachments.#": "BG-24", "attachments.#.id": "BT-122", "attachments.#.description": "BT-123",
	"attachments.#.uri": "BT-124", "attachments.#.data": "BT-125",

	"lines.#": "BG-25", "lines.#.id": "BT-126", "lines.#.note": "BT-127", "lines.#.note.#": "BT-127",
	"lines.#.quantity": "BT-129", "lines.#.unit": "BT-130", "lines.#.amount": "BT-131",
	"lines.#.period_start": "BT-134", "lines.#.period_end": "BT-135", "lines.#.net_price": "BT-146",
	"lines.#.price_base": "BT-149", "lines.#.vat_category": "BT-151", "lines.#.vat_rate": "BT-152",
	"lines.#.name": "BT-153", "lines.#.description": "BT-154", "lines.#.seller_id": "BT-155",
}

// termOf looks up the business term of key. Allowances and charges share
// their keys; the charge indicator noted before decides.
func termOf(key string, o Origins) string {
	parts := strings.Split(key, ".")
	for i, p := range parts {
		if _, err := strconv.Atoi(p); err == nil {
			parts[i] = "#"
		}
	}
	if parts[0] == "allowances_charges" && len(parts) > 1 {
		kind := "allowance"
		if c, ok := o[strings.Join(strings.Split(key, ".")[:2], ".")+".charge"]; ok && c.node != nil &&
			strings.TrimSpace(c.node.StringValue()) == "true" {
			kind = "charge"
		}
		parts = append([]string{kind}, parts[2:]...)
	}
	return terms[strings.Join(parts, ".")]
}

// NodePath is the path of an element with prefixes as written and a
// position where an element has siblings of the same name:
// /Invoice/cac:InvoiceLine[2]/cbc:LineExtensionAmount.
func NodePath(n *xmltree.Node) string {
	var p pather
	return p.path(n)
}

// pather builds NodePath for many elements of one document: the steps of
// all children of a parent are made at once and paths are kept, so noting
// every field of an invoice with thousands of lines stays linear (counting
// the siblings for each element was quadratic).
type pather struct {
	step map[*xmltree.Node]string // element → its step, position included
	full map[*xmltree.Node]string // element → its path
}

func (p *pather) path(n *xmltree.Node) string {
	if n == nil || n.Kind != xmltree.ElementNode {
		return ""
	}
	if s, ok := p.full[n]; ok {
		return s
	}
	if p.full == nil {
		p.full, p.step = map[*xmltree.Node]string{}, map[*xmltree.Node]string{}
	}
	s := p.path(n.Parent) + "/" + p.stepOf(n)
	p.full[n] = s
	return s
}

func (p *pather) stepOf(n *xmltree.Node) string {
	if s, ok := p.step[n]; ok {
		return s
	}
	if n.Parent == nil {
		return n.Name()
	}
	type name struct{ space, local string }
	count := map[name]int{}
	for _, c := range n.Parent.Children {
		if c.Kind == xmltree.ElementNode {
			count[name{c.Space, c.Local}]++
		}
	}
	pos := map[name]int{}
	for _, c := range n.Parent.Children {
		if c.Kind != xmltree.ElementNode {
			continue
		}
		k := name{c.Space, c.Local}
		pos[k]++
		s := c.Name()
		if count[k] > 1 {
			s += "[" + strconv.Itoa(pos[k]) + "]"
		}
		p.step[c] = s
	}
	return p.step[n]
}

// At returns the keys of the fields an element belongs to: the field that
// is the element itself or encloses it, most specific first, groups last.
// An element above all fields (a party, the whole invoice) gives none.
func (o Origins) At(n *xmltree.Node) []string { return o.index().at(n) }

// originIndex finds origins by element and by business term without
// going through all origins for each finding.
type originIndex struct {
	o      Origins
	byNode map[*xmltree.Node][]string
	byTerm map[string][]string
}

func (o Origins) index() *originIndex {
	x := &originIndex{o: o, byNode: map[*xmltree.Node][]string{}, byTerm: map[string][]string{}}
	for k, v := range o {
		x.byNode[v.node] = append(x.byNode[v.node], k)
		x.byTerm[v.Term] = append(x.byTerm[v.Term], k)
	}
	for _, ks := range x.byNode {
		slices.Sort(ks)
	}
	for _, ks := range x.byTerm {
		slices.Sort(ks)
	}
	return x
}

func (x *originIndex) at(n *xmltree.Node) []string {
	var fields, groups []string
	for e := n; e != nil; e = e.Parent {
		for _, k := range x.byNode[e] {
			if strings.HasPrefix(x.o[k].Term, "BG-") {
				groups = append(groups, k)
			} else {
				fields = append(fields, k)
			}
		}
	}
	return append(fields, groups...)
}

// mentioned returns the keys of the first of terms that has fields inside n.
func (x *originIndex) mentioned(n *xmltree.Node, terms []fields.Term) []string {
	for _, t := range terms {
		var keys []string
		for _, k := range x.byTerm[t.ID] {
			if inside(x.o[k].node, n) {
				keys = append(keys, k)
			}
		}
		if len(keys) > 0 {
			return keys
		}
	}
	return nil
}

func inside(n, ancestor *xmltree.Node) bool {
	for ; n != nil; n = n.Parent {
		if n == ancestor {
			return true
		}
	}
	return false
}

// AtLine returns the keys of the fields whose element spans line, smallest
// span first. For messages that only know a line (XML schema errors).
func (o Origins) AtLine(line int) []string {
	var out []string
	for k, v := range o {
		if v.Line <= line && line <= v.EndLine {
			out = append(out, k)
		}
	}
	span := func(k string) int { return o[k].EndLine - o[k].Line }
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(span(a)-span(b), strings.Compare(a, b)) })
	return out
}
