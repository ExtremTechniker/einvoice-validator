package engine

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/report"
	"github.com/ExtremTechniker/einvoice-validator/internal/schematron"
	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
	"github.com/ExtremTechniker/einvoice-validator/internal/xpath"
	"github.com/ExtremTechniker/einvoice-validator/internal/xsd"
	"github.com/ExtremTechniker/einvoice-validator/internal/xslt"
)

// The report step works like KoSIT's: the results of all validation steps
// go into a createReportInput document, the scenario's report stylesheet
// (createReport, or noScenarioReport) turns it into the VARL report, and
// the scenario's acceptMatch on that report is the recommendation.

const (
	nsIn   = "http://www.xoev.de/de/validator/framework/1/createreportinput"
	nsSVRL = "http://purl.oclc.org/dsdl/svrl"
	nsRep  = "http://www.xoev.de/de/validator/varl/1"
)

// SetReportStylesheet replaces the report stylesheet of every scenario and
// of the no-scenario case (for example a customization layer of KoSIT's
// default-report.xsl).
func (e *Engine) SetReportStylesheet(s *xslt.Stylesheet, name string) {
	for _, sc := range e.scenarios {
		sc.report = s
		sc.reportRes = resource{name: name, location: name}
	}
	e.noScenarioReport = s
}

// results collects what the validation steps produced, for the report input.
type results struct {
	wellformed *xmltree.SyntaxError
	parseErr   string
	xsd        []xsd.Error
	xsdRan     bool
	sch        []schResult
	procErrors []string
}

type schResult struct {
	res      resource
	findings []schematron.Finding
	ok       bool // produced SVRL
}

func node(space, prefix, local string, kids ...*xmltree.Node) *xmltree.Node {
	n := &xmltree.Node{Kind: xmltree.ElementNode, Space: space, Prefix: prefix, Local: local}
	for _, k := range kids {
		if k != nil {
			n.Children = append(n.Children, k)
		}
	}
	return n
}

func in(local string, kids ...*xmltree.Node) *xmltree.Node { return node(nsIn, "in", local, kids...) }

func textNode(s string) *xmltree.Node { return &xmltree.Node{Kind: xmltree.TextNode, Value: s} }

func setAttr(n *xmltree.Node, local, value string) {
	n.Attrs = append(n.Attrs, &xmltree.Node{Kind: xmltree.AttributeNode, Local: local, Value: value})
}

func inText(local, value string) *xmltree.Node { return in(local, textNode(value)) }

func resourceNode(r resource) *xmltree.Node {
	return node(nsScenarios, "s", "resource",
		node(nsScenarios, "s", "name", textNode(r.name)),
		node(nsScenarios, "s", "location", textNode(r.location)))
}

// copyScenario copies the scenario element as KoSIT (JAXB) serializes it:
// elements, attributes and text, no comments, no indentation.
func copyScenario(n *xmltree.Node) *xmltree.Node {
	c := &xmltree.Node{Kind: n.Kind, Space: n.Space, Local: n.Local, Prefix: "s", Value: n.Value}
	if n.Space != nsScenarios {
		c.Prefix = n.Prefix
	}
	for _, a := range n.Attrs {
		c.Attrs = append(c.Attrs, &xmltree.Node{Kind: xmltree.AttributeNode, Space: a.Space, Local: a.Local, Prefix: a.Prefix, Value: a.Value})
	}
	onlyElements := len(n.ChildElements()) > 0
	for _, k := range n.Children {
		switch k.Kind {
		case xmltree.ElementNode:
			c.Children = append(c.Children, copyScenario(k))
		case xmltree.TextNode:
			if onlyElements && strings.TrimSpace(k.Value) == "" {
				continue
			}
			// KoSIT reads the scenario with JAXB, which normalizes text by the
			// types of scenarios.xsd: xs:token/xs:anyURI collapse whitespace,
			// xs:normalizedString turns line breaks and tabs into spaces
			v := strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(k.Value)
			switch n.Local {
			case "name", "author", "location", "namespace", "customLevel":
				v = strings.Join(strings.Fields(v), " ")
			case "match", "acceptMatch":
				v = strings.TrimSpace(v)
			}
			c.Children = append(c.Children, textNode(v))
		}
	}
	return c
}

func syntaxError(msg, severity string, line, col int) *xmltree.Node {
	if line == 0 {
		line, col = -1, -1
	}
	return in("xmlSyntaxError",
		inText("message", msg),
		inText("severityCode", severity),
		inText("rowNumber", strconv.Itoa(line)),
		inText("columnNumber", strconv.Itoa(col)))
}

// reportInput builds KoSIT's createReportInput document.
func (e *Engine) reportInput(r *report.Report, sc *scenario, res *results) *xmltree.Document {
	root := in("createReportInput",
		in("engine", inText("name", r.Engine)),
		inText("timestamp", r.Timestamp.Format("2006-01-02T15:04:05.000Z07:00")),
		in("documentIdentification",
			in("documentHash", inText("hashAlgorithm", "SHA-256"), inText("hashValue", r.Hash)),
			inText("documentReference", r.Name)))
	setAttr(root, "frameworkVersion", "1.0.2")
	root.NS = map[string]string{"in": nsIn, "s": nsScenarios, "svrl": nsSVRL}
	if sc != nil {
		root.Children = append(root.Children, copyScenario(sc.node))
	}
	wf := in("validationResultsWellformedness")
	procErrors := res.procErrors
	parseMsg := res.parseErr
	if res.wellformed != nil {
		parseMsg = res.wellformed.Msg
	}
	if parseMsg != "" {
		// KoSIT reports parse errors from Saxon's document loader: with its
		// prefix, without position, and as a processing error as well
		msg := fmt.Sprintf("IOException while reading resource %s: SXXP0003   Error reported by XML parser: %s", r.Name, parseMsg)
		wf.Children = append(wf.Children, in("xmlSyntaxError", inText("message", msg), inText("severityCode", "SEVERITY_FATAL_ERROR")))
		procErrors = append([]string{msg}, procErrors...)
	}
	root.Children = append(root.Children, wf)
	if sc != nil && res.xsdRan {
		x := in("validationResultsXmlSchema", resourceNode(sc.schemaRes))
		for _, ve := range res.xsd {
			x.Children = append(x.Children, syntaxError(ve.Code+": "+ve.Msg, "SEVERITY_ERROR", ve.Line, ve.Col))
		}
		root.Children = append(root.Children, x)
	}
	for _, s := range res.sch {
		v := in("validationResultsSchematron", resourceNode(s.res))
		if s.ok {
			out := node(nsSVRL, "svrl", "schematron-output")
			for _, f := range s.findings {
				local := "failed-assert"
				if f.Report {
					local = "successful-report"
				}
				fa := node(nsSVRL, "svrl", local, node(nsSVRL, "svrl", "text", textNode(f.Text)))
				if f.ID != "" {
					setAttr(fa, "id", f.ID)
				}
				if f.Flag != "" {
					setAttr(fa, "flag", f.Flag)
				}
				if f.Role != "" {
					setAttr(fa, "role", f.Role)
				}
				setAttr(fa, "location", f.Location)
				setAttr(fa, "test", f.Test)
				out.Children = append(out.Children, fa)
			}
			v.Children = append(v.Children, in("results", out))
		}
		root.Children = append(root.Children, v)
	}
	if len(procErrors) > 0 {
		pe := in("processingError")
		for _, m := range procErrors {
			pe.Children = append(pe.Children, inText("error", m))
		}
		root.Children = append(root.Children, pe)
	}
	doc := xmltree.NewDocument("")
	doc.Root.Children = []*xmltree.Node{root}
	doc.Renumber()
	return doc
}

// runReport creates the VARL report with the report stylesheet and applies
// acceptMatch. Without a stylesheet the report stays as computed in Go.
func (e *Engine) runReport(r *report.Report, sc *scenario, res *results, doc *xmltree.Document) error {
	s := e.noScenarioReport
	if sc != nil {
		s = sc.report
	}
	if s == nil {
		return nil
	}
	input := e.reportInput(r, sc, res)
	var param xpath.Sequence
	switch {
	case doc != nil:
		param = xpath.Sequence{doc.Root}
	case res.wellformed != nil || res.parseErr != "":
		// KoSIT hands the stylesheet <error-message> with the reading error
		// instead of the unreadable document
		msg := res.parseErr
		if res.wellformed != nil {
			msg = res.wellformed.Msg
		}
		ed := xmltree.NewDocument("")
		ed.Root.Children = []*xmltree.Node{node("", "", "error-message",
			textNode(fmt.Sprintf("IOException while reading resource %s: SXXP0003   Error reported by XML parser: %s", r.Name, msg)))}
		ed.Renumber()
		param = xpath.Sequence{ed.Root}
	}
	varl, err := s.Transform(input, map[string]xpath.Sequence{"input-document": param})
	if err != nil {
		return fmt.Errorf("report stylesheet: %w", err)
	}
	r.VARL = varl
	root := varl.Element()
	if root == nil || root.Space != nsRep || root.Local != "report" {
		return fmt.Errorf("report stylesheet did not produce a rep:report")
	}
	if v, ok := root.Attr("valid"); ok {
		r.Valid = v == "true"
	}
	if sc == nil {
		r.Accepted = false // KoSIT: no scenario, no recommendation to accept
		return nil
	}
	ok, err := sc.acceptMatch.EvaluateBool(varl.Root, nil)
	if err != nil {
		return fmt.Errorf("acceptMatch: %w", err)
	}
	r.Accepted = ok
	return nil
}
