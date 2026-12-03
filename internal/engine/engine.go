// Package engine validates invoices like the KoSIT validator, in pure Go: it
// reads a KoSIT scenarios.xml, selects the scenario whose match expression
// fits the document, validates against the scenario's XML Schema and, if the
// document is schema valid, against its Schematron rules, then derives the
// accept/reject recommendation the same way KoSIT's report stylesheet does.
package engine

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode"

	"github.com/ExtremTechniker/einvoice-validator/internal/fields"
	"github.com/ExtremTechniker/einvoice-validator/internal/report"
	"github.com/ExtremTechniker/einvoice-validator/internal/schematron"
	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
	"github.com/ExtremTechniker/einvoice-validator/internal/xpath"
	"github.com/ExtremTechniker/einvoice-validator/internal/xsd"
	"github.com/ExtremTechniker/einvoice-validator/internal/xslt"
)

const nsScenarios = "http://www.xoev.de/de/validator/framework/1/scenarios"

// The only acceptMatch whose meaning is implemented (it is what every known
// configuration uses): accept iff the report's assessment is "accept".
const standardAcceptMatch = "/rep:report/rep:assessment[1]/rep:accept[1]"

// EngineName appears in reports.
const EngineName = "einvoice-validator (Go)"

// Engine is a loaded configuration. It is safe for concurrent use.
type Engine struct {
	Name             string
	scenarios        []*scenario
	fields           *fields.Table    // optional fields.tsv next to scenarios.xml
	noScenarioReport *xslt.Stylesheet // noScenarioReport stylesheet, if configured
}

// FieldsFile is the optional business term table next to scenarios.xml.
const FieldsFile = "fields.tsv"

type resource struct {
	name     string
	location string
}

type scenario struct {
	config       int // index of the configuration (precedence)
	name         string
	match        *xpath.Expr
	schema       *xsd.Schema
	schemaRes    resource
	schematrons  []schematron.Rules
	schematronRs []resource
	customLevels map[string]string // code -> level
	node         *xmltree.Node     // the <scenario> element (copied into the report input)
	report       *xslt.Stylesheet  // createReport stylesheet; nil: report computed in Go
	reportRes    resource
	acceptMatch  *xpath.Expr // evaluated on the report of the stylesheet
}

// Source is one KoSIT configuration: a directory and its scenario file.
type Source struct {
	FS        fs.FS
	Scenarios string
}

// LoadAll loads several configurations, like the KoSIT validator with more
// than one -s option. The order is the precedence: when a document matches
// scenarios of several configurations, the scenario of the first one is
// used (KoSIT rejects such a document; here a configuration can add formats
// without breaking another one). Within one configuration more than one
// matching scenario is an error, as in KoSIT. The no-scenario report and
// the field table come from the first configuration that has them.
func LoadAll(sources ...Source) (*Engine, error) {
	if len(sources) == 0 {
		return nil, errors.New("no configuration")
	}
	all := &Engine{}
	var names []string
	for i, src := range sources {
		e, err := Load(src.FS, src.Scenarios)
		if err != nil {
			return nil, err
		}
		for _, sc := range e.scenarios {
			sc.config = i
			all.scenarios = append(all.scenarios, sc)
		}
		if all.noScenarioReport == nil {
			all.noScenarioReport = e.noScenarioReport
		}
		if all.fields == nil {
			all.fields = e.fields
		}
		names = append(names, e.Name)
	}
	all.Name = strings.Join(names, " + ")
	return all, nil
}

// Load reads scenarios.xml from fsys and compiles everything it references.
func Load(fsys fs.FS, scenariosFile string) (*Engine, error) {
	data, err := fs.ReadFile(fsys, scenariosFile)
	if err != nil {
		return nil, err
	}
	doc, err := xmltree.Parse(data, scenariosFile)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", scenariosFile, err)
	}
	root := doc.Element()
	if root.Space != nsScenarios || root.Local != "scenarios" {
		return nil, fmt.Errorf("%s is not a KoSIT scenario configuration", scenariosFile)
	}
	base := path.Dir(scenariosFile)
	e := &Engine{}
	reports := map[string]*xslt.Stylesheet{}
	for _, el := range root.ChildElements() {
		switch el.Local {
		case "name":
			e.Name = strings.TrimSpace(el.StringValue())
		case "scenario":
			sc, err := loadScenario(fsys, base, el, reports)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", scenariosFile, err)
			}
			e.scenarios = append(e.scenarios, sc)
		case "noScenarioReport":
			r, err := readResource(base, el)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", scenariosFile, err)
			}
			if e.noScenarioReport, err = loadReport(fsys, r.location, reports); err != nil {
				return nil, fmt.Errorf("%s: noScenarioReport: %w", scenariosFile, err)
			}
		}
	}
	if len(e.scenarios) == 0 {
		return nil, fmt.Errorf("%s: no scenarios", scenariosFile)
	}
	ff := path.Join(base, FieldsFile)
	if _, err := fs.Stat(fsys, ff); err == nil {
		if e.fields, err = fields.Load(fsys, ff); err != nil {
			return nil, err
		}
	}
	return e, nil
}

func child(el *xmltree.Node, local string) *xmltree.Node {
	for _, c := range el.ChildElements() {
		if c.Local == local && c.Space == nsScenarios {
			return c
		}
	}
	return nil
}

func children(el *xmltree.Node, local string) []*xmltree.Node {
	var out []*xmltree.Node
	for _, c := range el.ChildElements() {
		if c.Local == local && c.Space == nsScenarios {
			out = append(out, c)
		}
	}
	return out
}

func text(el *xmltree.Node, local string) string {
	if c := child(el, local); c != nil {
		return strings.TrimSpace(c.StringValue())
	}
	return ""
}

func readResource(base string, el *xmltree.Node) (resource, error) {
	r := child(el, "resource")
	if r == nil {
		return resource{}, fmt.Errorf("<%s> without <resource>", el.Local)
	}
	loc, err := url.PathUnescape(text(r, "location"))
	if err != nil {
		return resource{}, err
	}
	// xs:token in scenarios.xsd: whitespace collapsed, as KoSIT reads it
	return resource{name: strings.Join(strings.Fields(text(r, "name")), " "), location: path.Join(base, loc)}, nil
}

// loadRules loads a compiled Schematron stylesheet. ISO-skeleton output
// (e.g. the FeRD rules) runs on the dedicated interpreter, which is faster
// and gives the same findings; anything else (SchXslt as used by CEN and
// KoSIT, other compilers) runs on the XSLT processor, as in KoSIT. The
// dedicated loader refuses every construct it does not know, so a
// stylesheet is never run partially.
func loadRules(fsys fs.FS, location string) (schematron.Rules, error) {
	if s, err := schematron.Load(fsys, location); err == nil {
		return s, nil
	} else if x, xerr := schematron.LoadXSLT(fsys, location); xerr == nil {
		return x, nil
	} else {
		return nil, fmt.Errorf("%w (as XSLT: %v)", err, xerr)
	}
}

func loadReport(fsys fs.FS, location string, cache map[string]*xslt.Stylesheet) (*xslt.Stylesheet, error) {
	if s, ok := cache[location]; ok {
		return s, nil
	}
	s, err := xslt.Load(fsys, location)
	if err != nil {
		return nil, err
	}
	cache[location] = s
	return s, nil
}

func loadScenario(fsys fs.FS, base string, el *xmltree.Node, reports map[string]*xslt.Stylesheet) (*scenario, error) {
	sc := &scenario{name: text(el, "name"), customLevels: map[string]string{}, node: el}
	ns := map[string]string{}
	for _, n := range children(el, "namespace") {
		prefix, _ := n.Attr("prefix")
		ns[prefix] = strings.TrimSpace(n.StringValue())
	}
	ns["xs"] = "http://www.w3.org/2001/XMLSchema"

	m, err := xpath.Compile(text(el, "match"), &xpath.StaticContext{Namespaces: ns})
	if err != nil {
		return nil, fmt.Errorf("scenario %q: match: %w", sc.name, err)
	}
	sc.match = m

	if cr := child(el, "createReport"); cr != nil {
		if sc.reportRes, err = readResource(base, cr); err != nil {
			return nil, err
		}
		if sc.report, err = loadReport(fsys, sc.reportRes.location, reports); err != nil {
			return nil, fmt.Errorf("scenario %q: createReport: %w", sc.name, err)
		}
	}
	am := text(el, "acceptMatch")
	if am == "" {
		am = standardAcceptMatch
	}
	if sc.acceptMatch, err = xpath.Compile(am, &xpath.StaticContext{Namespaces: ns}); err != nil {
		return nil, fmt.Errorf("scenario %q: acceptMatch: %w", sc.name, err)
	}
	if sc.report == nil && strings.Join(strings.Fields(am), "") != standardAcceptMatch {
		// without a report stylesheet the verdict is computed in Go, which
		// only knows the meaning of the standard acceptMatch
		return nil, fmt.Errorf("scenario %q: acceptMatch %q needs a createReport stylesheet", sc.name, am)
	}

	xs := child(el, "validateWithXmlSchema")
	if xs == nil {
		return nil, fmt.Errorf("scenario %q: no validateWithXmlSchema", sc.name)
	}
	if sc.schemaRes, err = readResource(base, xs); err != nil {
		return nil, err
	}
	if sc.schema, err = xsd.Load(fsys, sc.schemaRes.location); err != nil {
		return nil, fmt.Errorf("scenario %q: %w", sc.name, err)
	}

	for _, v := range children(el, "validateWithSchematron") {
		r, err := readResource(base, v)
		if err != nil {
			return nil, err
		}
		s, err := loadRules(fsys, r.location)
		if err != nil {
			return nil, fmt.Errorf("scenario %q: %w", sc.name, err)
		}
		sc.schematrons = append(sc.schematrons, s)
		sc.schematronRs = append(sc.schematronRs, r)
	}

	// customLevel may stand in the scenario or (KoSIT XRechnung) in createReport
	var levels []*xmltree.Node
	levels = append(levels, children(el, "customLevel")...)
	if cr := child(el, "createReport"); cr != nil {
		levels = append(levels, children(cr, "customLevel")...)
	}
	for _, cl := range levels {
		level, _ := cl.Attr("level")
		for _, code := range strings.Fields(cl.StringValue()) {
			sc.customLevels[code] = level
		}
	}
	return sc, nil
}

// Scenarios lists the scenario names.
func (e *Engine) Scenarios() []string {
	out := make([]string, len(e.scenarios))
	for i, s := range e.scenarios {
		out[i] = s.name
	}
	return out
}

// Validate checks one XML document; name is its reference in the report.
// The error is only for a cancelled context; everything about the document
// is in the report.
func (e *Engine) Validate(ctx context.Context, data []byte, name string) (*report.Report, error) {
	sum := sha256.Sum256(data)
	r := &report.Report{
		Engine:    EngineName + ", " + e.Name,
		Timestamp: time.Now(),
		Hash:      base64.StdEncoding.EncodeToString(sum[:]),
		Name:      name,
	}
	res := &results{}

	doc, err := xmltree.Parse(data, "")
	if err != nil {
		msg := report.Message{Level: "error", Code: "generic-error", Text: err.Error()}
		var se *xmltree.SyntaxError
		if errors.As(err, &se) {
			msg.Text, msg.Line, msg.Column = se.Msg, se.Line, se.Col
			res.wellformed = se
		} else {
			res.parseErr = err.Error()
		}
		r.AddStep(report.Step{ID: "val-xml", Messages: []report.Message{msg}})
		return e.finish(r, nil, res, nil), nil
	}

	sc, problem := e.selectScenario(doc)
	if sc == nil {
		r.AddStep(report.Step{ID: "val-scenario", Messages: []report.Message{{Level: "error", Code: "no-scenario", Text: problem + describeDocument(doc)}}})
		return e.finish(r, nil, res, doc), nil
	}
	r.ScenarioMatched = true
	r.Scenario = sc.name
	r.Document = documentData(doc)

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	xsdStep := report.Step{ID: "val-xsd", Resource: sc.schemaRes.name, Location: sc.schemaRes.location}
	res.xsdRan = true
	res.xsd = sc.schema.Validate(doc)
	for _, ve := range res.xsd {
		xsdStep.Messages = append(xsdStep.Messages, report.Message{Level: "error", Code: ve.Code, Text: ve.Msg, Line: ve.Line, Column: ve.Col})
	}
	r.AddStep(xsdStep)

	// KoSIT skips Schematron for schema-invalid documents.
	if len(xsdStep.Messages) == 0 {
		for i, s := range sc.schematrons {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			step := report.Step{ID: fmt.Sprintf("val-sch.%d", i+1), Resource: sc.schematronRs[i].name, Location: sc.schematronRs[i].location}
			findings, err := s.Run(doc)
			if err != nil {
				r.ProcessingError = err.Error()
				res.procErrors = append(res.procErrors, err.Error())
				res.sch = append(res.sch, schResult{res: sc.schematronRs[i]})
				r.AddStep(step)
				break
			}
			res.sch = append(res.sch, schResult{res: sc.schematronRs[i], findings: findings, ok: true})
			for _, f := range findings {
				m := sc.message(f)
				if e.fields != nil {
					m.Field, m.InvoiceLine = e.fields.Locate(doc, m.Location)
					m.Terms = e.fields.Mentioned(m.Text)
				}
				step.Messages = append(step.Messages, m)
				if pe := reportInputError(f); pe != "" && r.ProcessingError == "" {
					r.ProcessingError = pe
					res.procErrors = append(res.procErrors, pe)
				}
			}
			r.AddStep(step)
		}
	}
	return e.finish(r, sc, res, doc), nil
}

// finish computes the verdict in Go and then, if the configuration has a
// report stylesheet, lets the stylesheet and acceptMatch decide, as KoSIT does.
func (e *Engine) finish(r *report.Report, sc *scenario, res *results, doc *xmltree.Document) *report.Report {
	r.Finish()
	if err := e.runReport(r, sc, res, doc); err != nil {
		if r.ProcessingError == "" {
			r.ProcessingError = err.Error()
		}
		r.Accepted = false
		r.Valid = false
	}
	return r
}

func (e *Engine) selectScenario(doc *xmltree.Document) (*scenario, string) {
	var hits []*scenario
	for _, s := range e.scenarios {
		if len(hits) > 0 && s.config != hits[0].config {
			break // a configuration with precedence already matched
		}
		ok, err := s.match.EvaluateBool(doc.Root, nil)
		if err == nil && ok {
			hits = append(hits, s)
		}
	}
	switch len(hits) {
	case 1:
		return hits[0], ""
	case 0:
		return nil, "None of the loaded scenarios matches the specified document"
	}
	return nil, "More than one scenario matches the specified document"
}

// describeDocument says what the document claims to be, so that a missing
// scenario is understandable: root element and specification identifier
// (CII/ZUGFeRD 1 GuidelineSpecifiedDocumentContextParameter/ID, UBL
// CustomizationID).
func describeDocument(doc *xmltree.Document) string {
	root := doc.Element()
	if root == nil {
		return ""
	}
	find := func(n *xmltree.Node, locals ...string) *xmltree.Node {
		for _, l := range locals {
			var next *xmltree.Node
			for _, c := range n.ChildElements() {
				if c.Local == l {
					next = c
					break
				}
			}
			if next == nil {
				return nil
			}
			n = next
		}
		return n
	}
	var id *xmltree.Node
	switch root.Local {
	case "CrossIndustryInvoice":
		id = find(root, "ExchangedDocumentContext", "GuidelineSpecifiedDocumentContextParameter", "ID")
	case "CrossIndustryDocument":
		id = find(root, "SpecifiedExchangedDocumentContext", "GuidelineSpecifiedDocumentContextParameter", "ID")
	case "Invoice", "CreditNote":
		id = find(root, "CustomizationID")
	}
	var b strings.Builder
	fmt.Fprintf(&b, " (root element %s", root.Local)
	if id == nil {
		b.WriteString(", no specification identifier")
	} else {
		fmt.Fprintf(&b, ", specification identifier %q", strings.TrimSpace(id.StringValue()))
	}
	b.WriteString(")")
	g := ""
	if id != nil {
		g = strings.ToLower(id.StringValue())
	}
	switch {
	case strings.Contains(g, "xrechnung"):
		b.WriteString(": this XRechnung version is not supported by the loaded configurations")
	case root.Local == "CrossIndustryDocument":
		b.WriteString(": ZUGFeRD 1.0 is not supported")
	case id != nil:
		b.WriteString(": this specification identifier is not supported by the loaded configurations")
	}
	return b.String()
}

// reportInputError mirrors KoSIT's ValidateReportInputAction: the SVRL is
// validated against svrl-kosit.xsd, where failed-assert/successful-report
// require an NMTOKEN id. A violation stops processing with an undefined
// verdict, whatever the finding's flag.
func reportInputError(f schematron.Finding) string {
	elem := "svrl:failed-assert"
	if f.Report {
		elem = "svrl:successful-report"
	}
	switch {
	case f.ID == "":
		return fmt.Sprintf("Report input has errors [cvc-complex-type.4: Attribute 'id' must appear on element '%s'.] (rule test %q)", elem, f.Test)
	case !isNMTOKEN(f.ID):
		return fmt.Sprintf("Report input has errors [cvc-datatype-valid.1.2.1: '%s' is not a valid value for 'NMTOKEN'.] (element '%s')", f.ID, elem)
	}
	return ""
}

func isNMTOKEN(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		switch {
		case c == '-' || c == '.' || c == '_' || c == ':' || c == 0xB7:
		case unicode.IsLetter(c) || unicode.IsDigit(c) || unicode.Is(unicode.Mn, c) || unicode.Is(unicode.Mc, c):
		default:
			return false
		}
	}
	return true
}

// message maps an SVRL finding like KoSIT's default-report.xsl.
func (sc *scenario) message(f schematron.Finding) report.Message {
	level := "error"
	has := func(vals ...string) bool {
		for _, v := range vals {
			if f.Flag == v || f.Role == v {
				return true
			}
		}
		return false
	}
	switch {
	case has("fatal", "error"):
		level = "error"
	case has("warning", "warn"):
		level = "warning"
	case has("information", "info"):
		level = "information"
	}
	code := f.ID
	if code == "" {
		code = "UNSPECIFIC"
	}
	if l, ok := sc.customLevels[code]; ok {
		level = l
	}
	return report.Message{
		Level:    level,
		Code:     code,
		Text:     strings.Join(strings.Fields(f.Text), " "),
		Location: f.Location,
	}
}

var docDataNS = &xpath.StaticContext{Namespaces: map[string]string{
	"rsm": "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice:100",
	"ram": "urn:un:unece:uncefact:data:standard:ReusableAggregateBusinessInformationEntity:100",
	"udt": "urn:un:unece:uncefact:data:standard:UnqualifiedDataType:100",
	"cbc": "urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2",
	"cac": "urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2",
}}

var (
	docSeller = xpath.MustCompile("(/*/cac:AccountingSupplierParty/cac:Party/cac:PartyLegalEntity/cbc:RegistrationName, /rsm:CrossIndustryInvoice/rsm:SupplyChainTradeTransaction/ram:ApplicableHeaderTradeAgreement/ram:SellerTradeParty/ram:Name)", docDataNS)
	docID     = xpath.MustCompile("(/*/cbc:ID, /rsm:CrossIndustryInvoice/rsm:ExchangedDocument/ram:ID)", docDataNS)
	docDate   = xpath.MustCompile("(/*/cbc:IssueDate, /rsm:CrossIndustryInvoice/rsm:ExchangedDocument/ram:IssueDateTime/udt:DateTimeString)", docDataNS)
)

// documentData extracts seller, invoice number and date like
// xrechnung-report.xsl (CII and UBL).
func documentData(doc *xmltree.Document) report.DocumentData {
	first := func(e *xpath.Expr) string {
		s, err := e.Evaluate(doc.Root, nil)
		if err != nil || len(s) == 0 {
			return ""
		}
		v, _ := xpath.EvaluateStringItem(s[0])
		return strings.TrimSpace(v)
	}
	return report.DocumentData{Seller: first(docSeller), ID: first(docID), IssueDate: first(docDate)}
}
