// Package report holds the validation result and renders it as JSON, as a
// VARL report (the KoSIT validator's XML format), as text and as HTML.
package report

import (
	"fmt"
	"strings"
	"time"

	"github.com/ExtremTechniker/einvoice-validator/internal/fields"
	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

// Message is a single finding of one validation step.
type Message struct {
	Step     string `json:"step"`
	ID       string `json:"id,omitempty"`
	Level    string `json:"level"` // error, warning, information
	Code     string `json:"code,omitempty"`
	Text     string `json:"text"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
	Location string `json:"location,omitempty"`
	// Field is the invoice field (business term) the message is about,
	// derived from Location; InvoiceLine is the invoice line ID (BT-126)
	// when the location is inside an invoice line.
	Field       *fields.Term `json:"field,omitempty"`
	InvoiceLine string       `json:"invoice_line,omitempty"`
	// Terms are the business terms the message text mentions.
	Terms []fields.Term `json:"terms,omitempty"`
}

// Step is the result of one validation step (val-xml, val-xsd, val-sch.N).
type Step struct {
	ID       string    `json:"id"`
	Resource string    `json:"resource,omitempty"`
	Location string    `json:"-"`
	Valid    bool      `json:"valid"`
	Messages []Message `json:"-"`
}

// DocumentData is what was recognised in the invoice.
type DocumentData struct {
	Seller    string `json:"seller,omitempty"`
	ID        string `json:"id,omitempty"`
	IssueDate string `json:"issue_date,omitempty"`
}

// Report is the validation result.
type Report struct {
	// Accepted is the recommendation (KoSIT "accept"): scenario found, schema
	// valid, rules ran and no message has level error.
	Accepted bool `json:"accepted"`
	// Valid is false as soon as any step produced a warning or an error.
	Valid           bool         `json:"valid"`
	ScenarioMatched bool         `json:"scenario_matched"`
	Scenario        string       `json:"scenario,omitempty"`
	Document        DocumentData `json:"document"`
	Steps           []Step       `json:"steps"`
	Messages        []Message    `json:"messages"`
	Errors          int          `json:"errors"`
	Warnings        int          `json:"warnings"`
	Infos           int          `json:"infos"`
	// ProcessingError is set when the rules could not be evaluated (for
	// example a dynamic XPath error on malformed amounts). There is no
	// recommendation then; Accepted is false.
	ProcessingError string `json:"processing_error,omitempty"`

	// Omitted is the number of messages a View left out.
	Omitted int `json:"omitted_messages,omitempty"`
	// Variant is the report variant of a View (full, short, clerk).
	Variant string `json:"report,omitempty"`
	// Profile is the profile the invoice declares (set by the caller).
	Profile string `json:"-"`

	// VARL is the report document of the configuration's report stylesheet
	// (KoSIT format), if the configuration has one.
	VARL *xmltree.Document `json:"-"`

	Engine    string    `json:"-"`
	Timestamp time.Time `json:"-"`
	Name      string    `json:"-"`
	Hash      string    `json:"-"` // base64 SHA-256 of the validated document
}

// AddStep appends a step and indexes its messages.
func (r *Report) AddStep(s Step) {
	s.Valid = true
	for i := range s.Messages {
		m := &s.Messages[i]
		m.Step = s.ID
		m.ID = fmt.Sprintf("%s.%d", s.ID, i+1)
		switch m.Level {
		case "error":
			r.Errors++
			s.Valid = false
		case "warning":
			r.Warnings++
			s.Valid = false
		default:
			r.Infos++
		}
	}
	r.Steps = append(r.Steps, s)
	r.Messages = append(r.Messages, s.Messages...)
}

// Finish computes Valid and Accepted.
func (r *Report) Finish() {
	r.Valid = r.ProcessingError == "" && r.ScenarioMatched
	for _, s := range r.Steps {
		if !s.Valid {
			r.Valid = false
		}
	}
	r.Accepted = r.ScenarioMatched && r.ProcessingError == "" && r.Errors == 0
	if r.Steps == nil {
		r.Steps = []Step{}
	}
	if r.Messages == nil {
		r.Messages = []Message{}
	}
}

// Verdict is ACCEPTED, REJECTED or ERROR.
func (r *Report) Verdict() string {
	switch {
	case r.ProcessingError != "":
		return "ERROR"
	case r.Accepted:
		return "ACCEPTED"
	}
	return "REJECTED"
}

// Summary is a short plain text description, one finding per line.
func (r *Report) Summary() string {
	var b strings.Builder
	scenario := r.Scenario
	if !r.ScenarioMatched {
		scenario = "no scenario matched"
	}
	fmt.Fprintf(&b, "%s (%s) - %d error(s), %d warning(s), %d info(s)\n", r.Verdict(), scenario, r.Errors, r.Warnings, r.Infos)
	if r.ProcessingError != "" {
		fmt.Fprintf(&b, "[processing error] %s\n", r.ProcessingError)
	}
	for _, m := range r.Messages {
		fmt.Fprintf(&b, "[%s] %s", m.Level, m.Step)
		if m.Code != "" {
			fmt.Fprintf(&b, " %s", m.Code)
		}
		if m.Line > 0 {
			fmt.Fprintf(&b, " (line %d:%d)", m.Line, m.Column)
		}
		fmt.Fprintf(&b, ": %s", m.Text)
		if m.Location != "" {
			fmt.Fprintf(&b, " @ %s", m.Location)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
