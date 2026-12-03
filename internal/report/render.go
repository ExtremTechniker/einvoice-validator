package report

import (
	"bytes"
	_ "embed"
	"encoding/xml"
	"fmt"
	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
	"github.com/ExtremTechniker/einvoice-validator/internal/xslt"
	"html/template"
	"strings"
	"time"
)

func esc(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// XML renders the report in the KoSIT validator's VARL format
// (http://www.xoev.de/de/validator/varl/1): the report of the
// configuration's report stylesheet, or one generated in Go without one.
func (r *Report) XML() []byte {
	if r.VARL != nil {
		return xslt.Serialize(r.VARL.Root, true, true)
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	fmt.Fprintf(&b, `<rep:report xmlns:rep="http://www.xoev.de/de/validator/varl/1" xmlns:s="http://www.xoev.de/de/validator/framework/1/scenarios" varlVersion="1.0.0" valid="%t">`+"\n", r.Valid)
	fmt.Fprintf(&b, "  <rep:engine><rep:name>%s</rep:name></rep:engine>\n", esc(r.Engine))
	fmt.Fprintf(&b, "  <rep:timestamp>%s</rep:timestamp>\n", r.Timestamp.Format(time.RFC3339Nano))
	b.WriteString("  <rep:documentIdentification>\n")
	fmt.Fprintf(&b, "    <rep:documentHash><rep:hashAlgorithm>SHA-256</rep:hashAlgorithm><rep:hashValue>%s</rep:hashValue></rep:documentHash>\n", esc(r.Hash))
	fmt.Fprintf(&b, "    <rep:documentReference>%s</rep:documentReference>\n", esc(r.Name))
	b.WriteString("  </rep:documentIdentification>\n")

	wrapper := "noScenarioMatched"
	if r.ScenarioMatched {
		wrapper = "scenarioMatched"
	}
	fmt.Fprintf(&b, "  <rep:%s>\n", wrapper)
	if r.ScenarioMatched {
		fmt.Fprintf(&b, "    <s:scenario><s:name>%s</s:name></s:scenario>\n", esc(r.Scenario))
		b.WriteString("    <rep:documentData>")
		if r.Document.Seller != "" {
			fmt.Fprintf(&b, "<seller>%s</seller>", esc(r.Document.Seller))
		}
		if r.Document.ID != "" {
			fmt.Fprintf(&b, "<id>%s</id>", esc(r.Document.ID))
		}
		if r.Document.IssueDate != "" {
			fmt.Fprintf(&b, "<issueDate>%s</issueDate>", esc(r.Document.IssueDate))
		}
		b.WriteString("</rep:documentData>\n")
	}
	for _, s := range r.Steps {
		fmt.Fprintf(&b, "    <rep:validationStepResult id=\"%s\" valid=\"%t\">\n", esc(s.ID), s.Valid)
		if s.Resource != "" {
			fmt.Fprintf(&b, "      <s:resource><s:name>%s</s:name><s:location>%s</s:location></s:resource>\n", esc(s.Resource), esc(s.Location))
		}
		for _, m := range s.Messages {
			fmt.Fprintf(&b, "      <rep:message id=\"%s\" level=\"%s\"", esc(m.ID), esc(m.Level))
			if m.Code != "" {
				fmt.Fprintf(&b, " code=\"%s\"", esc(m.Code))
			}
			if m.Line > 0 {
				fmt.Fprintf(&b, " lineNumber=\"%d\" columnNumber=\"%d\"", m.Line, m.Column)
			}
			if m.Location != "" {
				fmt.Fprintf(&b, " xpathLocation=\"%s\"", esc(m.Location))
			}
			fmt.Fprintf(&b, ">%s</rep:message>\n", esc(m.Text))
		}
		b.WriteString("    </rep:validationStepResult>\n")
	}
	fmt.Fprintf(&b, "  </rep:%s>\n", wrapper)
	if r.ProcessingError != "" {
		fmt.Fprintf(&b, "  <rep:processingError>%s</rep:processingError>\n", esc(r.ProcessingError))
	}
	if r.Accepted {
		b.WriteString("  <rep:assessment><rep:accept/></rep:assessment>\n")
	} else {
		b.WriteString("  <rep:assessment><rep:reject/></rep:assessment>\n")
	}
	b.WriteString("</rep:report>\n")
	return []byte(b.String())
}

//go:embed report.html
var htmlSource string

var htmlTemplate = template.Must(template.New("report").Parse(htmlSource))

// KoSITHTML returns the HTML report the report stylesheet embedded in the
// VARL report (rep:assessment/*/rep:explanation), as KoSIT's --html option
// extracts it; nil without a report stylesheet.
func (r *Report) KoSITHTML() []byte {
	if r.VARL == nil {
		return nil
	}
	var find func(n *xmltree.Node) *xmltree.Node
	find = func(n *xmltree.Node) *xmltree.Node {
		if n.Kind == xmltree.ElementNode && n.Local == "explanation" && n.Space == "http://www.xoev.de/de/validator/varl/1" {
			for _, c := range n.Children {
				if c.Kind == xmltree.ElementNode {
					return c
				}
			}
		}
		for _, c := range n.Children {
			if f := find(c); f != nil {
				return f
			}
		}
		return nil
	}
	h := find(r.VARL.Root)
	if h == nil {
		return nil
	}
	return append([]byte("<!DOCTYPE html>\n"), xslt.Serialize(h, false, false)...)
}
