package report

import (
	"bytes"
	_ "embed"
	"encoding/xml"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/ExtremTechniker/einvoice-validator/internal/fields"
)

// Text renders a View as plain text in its variant.
func (r *Report) Text() string {
	switch r.Variant {
	case VariantShort:
		return r.shortText()
	case VariantClerk:
		return r.clerkText()
	}
	s := r.Summary()
	if r.Omitted > 0 {
		s += fmt.Sprintf("(%d more message(s) not shown)\n", r.Omitted)
	}
	return s
}

func (r *Report) shortText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s", r.Verdict())
	if r.ScenarioMatched {
		fmt.Fprintf(&b, " | %s", r.Scenario)
	} else {
		b.WriteString(" | no scenario matched")
	}
	if d := r.Document; d.ID != "" || d.Seller != "" {
		fmt.Fprintf(&b, " | %s %s %s", d.ID, FormatDate(d.IssueDate), d.Seller)
	}
	fmt.Fprintf(&b, " | %d error(s), %d warning(s)\n", r.Errors, r.Warnings)
	if r.ProcessingError != "" {
		fmt.Fprintf(&b, "  processing error: %s\n", r.ProcessingError)
	}
	for _, m := range r.Messages {
		b.WriteString("  ")
		if m.Code != "" {
			b.WriteString(m.Code + ": ")
		}
		b.WriteString(m.Text)
		b.WriteByte('\n')
	}
	if r.Omitted > 0 {
		fmt.Fprintf(&b, "  (%d more message(s) not shown)\n", r.Omitted)
	}
	return b.String()
}

// FormatDate turns a CII date (format 102, YYYYMMDD) into DD.MM.YYYY.
func FormatDate(d string) string {
	for _, layout := range []string{"20060102", "2006-01-02"} {
		if t, err := time.Parse(layout, strings.TrimSpace(d)); err == nil {
			return t.Format("02.01.2006")
		}
	}
	return d
}

// ClerkVerdict is the verdict in German with what to do about it.
func (r *Report) ClerkVerdict() (title, advice string) {
	switch {
	case r.ProcessingError != "":
		return "Prüfung nicht möglich", "Die Rechnung konnte nicht vollständig geprüft werden. Bitte nicht automatisch verarbeiten und die technische Ansprechperson informieren."
	case !r.ScenarioMatched:
		return "Abgelehnt", "Die Datei ist keine E-Rechnung in einem unterstützten Format (ZUGFeRD 2.x / Factur-X, XRechnung 3.0, EN 16931 in UBL oder CII)."
	case r.Accepted && r.Warnings > 0:
		return "Angenommen mit Hinweisen", "Die Rechnung erfüllt die Vorgaben. Die Hinweise unten sollten mit dem Rechnungssteller geklärt werden, sind aber kein Grund zur Ablehnung."
	case r.Accepted:
		return "Angenommen", "Die Rechnung erfüllt die Vorgaben und kann verarbeitet werden."
	}
	return "Abgelehnt", "Die Rechnung erfüllt die Vorgaben nicht. Bitte beim Rechnungssteller eine korrigierte Rechnung anfordern und die Fehler unten mitteilen."
}

// ClerkVerdictTitle is the German verdict (for templates).
func (r *Report) ClerkVerdictTitle() string { t, _ := r.ClerkVerdict(); return t }

// ClerkVerdictAdvice says what to do about the verdict (for templates).
func (r *Report) ClerkVerdictAdvice() string { _, a := r.ClerkVerdict(); return a }

// ClerkGroup is one level of messages in the clerk report.
type ClerkGroup struct {
	Title    string
	Level    string
	Messages []ClerkMessage
}

// ClerkMessage is a message described by invoice field instead of XPath.
type ClerkMessage struct {
	Where string // "Rechnungsposition 2 › BT-131 Invoice line net amount"
	Code  string
	Text  string
	Terms []fields.Term
}

// ClerkGroups groups the messages by level (errors first).
func (r *Report) ClerkGroups() []ClerkGroup {
	groups := []ClerkGroup{{Title: "Fehler", Level: "error"}, {Title: "Warnungen", Level: "warning"}, {Title: "Hinweise", Level: "information"}}
	for _, m := range r.Messages {
		cm := ClerkMessage{Code: m.Code, Text: clerkText(m), Where: where(m)}
		shown := whereTerm(m)
		for _, t := range m.Terms {
			if shown != nil && t.ID == shown.ID {
				continue // already named in Where
			}
			cm.Terms = append(cm.Terms, t)
		}
		for i := range groups {
			if groups[i].Level == m.Level {
				groups[i].Messages = append(groups[i].Messages, cm)
			}
		}
	}
	out := groups[:0]
	for _, g := range groups {
		if len(g.Messages) > 0 {
			out = append(out, g)
		}
	}
	return out
}

func where(m Message) string {
	var parts []string
	if m.InvoiceLine != "" {
		parts = append(parts, "Rechnungsposition "+m.InvoiceLine)
	}
	if f := whereTerm(m); f != nil {
		parts = append(parts, strings.TrimSpace(f.ID+" "+f.Name))
	}
	switch {
	case len(parts) > 0:
		return strings.Join(parts, " › ")
	case m.Step == "val-xsd" || m.Step == "val-xml":
		return "Technischer Aufbau der XML-Datei"
	case m.Step == "val-scenario":
		return "Rechnungsart / Profil"
	}
	return "Rechnung allgemein"
}

// whereTerm is the field a message is shown under: the field of its
// location, unless that is only the invoice or a grouping (BG-0, …-00) and
// the rule text names a field; then (and without a location, e.g. UBL) the
// first field the text names.
func whereTerm(m Message) *fields.Term {
	weak := m.Field == nil || m.Field.ID == "BG-0" || strings.HasSuffix(m.Field.ID, "-00")
	if weak && len(m.Terms) > 0 {
		t := m.Terms[0]
		return &t
	}
	return m.Field
}

// clerkText drops the "[CODE]-" prefix the rule texts repeat.
func clerkText(m Message) string {
	t := strings.TrimSpace(m.Text)
	if m.Code != "" {
		for _, p := range []string{"[" + m.Code + "]-", "[" + m.Code + "] -", "[" + m.Code + "]"} {
			if strings.HasPrefix(t, p) {
				return strings.TrimSpace(t[len(p):])
			}
		}
	}
	return t
}

// maxTerms limits "Betrifft auch": rules that list 20 fields help nobody.
const maxTerms = 6

func termList(ts []fields.Term) string {
	var s []string
	for i, t := range ts {
		if i == maxTerms {
			s = append(s, fmt.Sprintf("und %d weitere", len(ts)-maxTerms))
			break
		}
		s = append(s, strings.TrimSpace(t.ID+" "+t.Name))
	}
	return strings.Join(s, "; ")
}

func (r *Report) clerkText() string {
	var b strings.Builder
	title, advice := r.ClerkVerdict()
	fmt.Fprintf(&b, "Prüfergebnis: %s\n%s\n\n", strings.ToUpper(title), advice)
	d := r.Document
	if d.ID != "" {
		fmt.Fprintf(&b, "Rechnung:         %s", d.ID)
		if d.IssueDate != "" {
			fmt.Fprintf(&b, " vom %s", FormatDate(d.IssueDate))
		}
		b.WriteByte('\n')
	}
	if d.Seller != "" {
		fmt.Fprintf(&b, "Rechnungssteller: %s\n", d.Seller)
	}
	if r.ScenarioMatched {
		fmt.Fprintf(&b, "Profil:           %s\n", r.Scenario)
	}
	for _, g := range r.ClerkGroups() {
		fmt.Fprintf(&b, "\n%s (%d)\n", g.Title, len(g.Messages))
		for i, m := range g.Messages {
			fmt.Fprintf(&b, "%3d. %s\n     %s", i+1, m.Where, m.Text)
			if m.Code != "" {
				fmt.Fprintf(&b, " [%s]", m.Code)
			}
			b.WriteByte('\n')
			if len(m.Terms) > 0 {
				fmt.Fprintf(&b, "     Betrifft auch: %s\n", termList(m.Terms))
			}
		}
	}
	if r.Omitted > 0 {
		fmt.Fprintf(&b, "\n(%d weitere Meldung(en) nicht angezeigt)\n", r.Omitted)
	}
	if r.ProcessingError != "" {
		fmt.Fprintf(&b, "\nTechnische Details: %s\n", r.ProcessingError)
	}
	return b.String()
}

//go:embed clerk.html
var clerkSource string

var clerkTemplate = template.Must(template.New("clerk").Funcs(template.FuncMap{
	"date":  FormatDate,
	"terms": termList,
}).Parse(clerkSource))

// HTML renders a human readable report in the View's variant.
func (r *Report) HTML() []byte {
	if r.Variant == VariantKoSIT {
		if h := r.KoSITHTML(); h != nil {
			return h
		}
	}
	t := htmlTemplate
	if r.Variant == VariantClerk {
		t = clerkTemplate
	}
	var b bytes.Buffer
	if err := t.Execute(&b, r); err != nil {
		return []byte("<!DOCTYPE html><pre>" + template.HTMLEscapeString(err.Error()) + "</pre>")
	}
	return b.Bytes()
}

// Line is the compact one-line summary of a validated file (JSON Lines).
type Line struct {
	File     string        `json:"file"`
	Verdict  string        `json:"verdict"`
	Accepted bool          `json:"accepted"`
	Profile  string        `json:"profile,omitempty"`
	Scenario string        `json:"scenario,omitempty"`
	Errors   int           `json:"errors"`
	Warnings int           `json:"warnings"`
	Infos    int           `json:"infos"`
	Error    string        `json:"error,omitempty"` // file could not be read / no invoice XML
	Messages []LineMessage `json:"messages,omitempty"`
	Omitted  int           `json:"omitted_messages,omitempty"`
	Duration int64         `json:"duration_ms"`
}

// LineMessage is a message in a Line.
type LineMessage struct {
	Level       string `json:"level"`
	Code        string `json:"code,omitempty"`
	Field       string `json:"field,omitempty"`
	InvoiceLine string `json:"invoice_line,omitempty"`
	Location    string `json:"location,omitempty"`
	Text        string `json:"text"`
}

// Line summarises a View.
func (r *Report) Line(file string, d time.Duration) Line {
	l := Line{File: file, Verdict: r.Verdict(), Accepted: r.Accepted, Profile: r.Profile, Scenario: r.Scenario,
		Errors: r.Errors, Warnings: r.Warnings, Infos: r.Infos, Omitted: r.Omitted, Duration: d.Milliseconds()}
	if r.ProcessingError != "" {
		l.Error = r.ProcessingError
	}
	for _, m := range r.Messages {
		lm := LineMessage{Level: m.Level, Code: m.Code, InvoiceLine: m.InvoiceLine, Location: m.Location, Text: m.Text}
		if m.Field != nil {
			lm.Field = m.Field.ID
		}
		l.Messages = append(l.Messages, lm)
	}
	return l
}

// JUnit renders results as a JUnit XML test report: one test case per file,
// a failure for a rejected invoice, an error for an unreadable file or a
// processing error. Warnings and information go to system-out.
func JUnit(lines []Line) []byte {
	type failure struct {
		Message string `xml:"message,attr"`
		Type    string `xml:"type,attr"`
		Body    string `xml:",chardata"`
	}
	type testcase struct {
		Name      string   `xml:"name,attr"`
		Classname string   `xml:"classname,attr"`
		Time      string   `xml:"time,attr"`
		Failure   *failure `xml:"failure,omitempty"`
		Error     *failure `xml:"error,omitempty"`
		SystemOut string   `xml:"system-out,omitempty"`
	}
	type suite struct {
		XMLName  xml.Name   `xml:"testsuite"`
		Name     string     `xml:"name,attr"`
		Tests    int        `xml:"tests,attr"`
		Failures int        `xml:"failures,attr"`
		Errors   int        `xml:"errors,attr"`
		Time     string     `xml:"time,attr"`
		Cases    []testcase `xml:"testcase"`
	}
	s := suite{Name: "einvoice-validator", Tests: len(lines)}
	var total int64
	for _, l := range lines {
		total += l.Duration
		tc := testcase{Name: l.File, Classname: "invoice", Time: seconds(l.Duration)}
		if l.Profile != "" {
			tc.Classname = "invoice." + strings.ReplaceAll(l.Profile, " ", "")
		}
		var errs, other strings.Builder
		for _, m := range l.Messages {
			line := m.Level + " " + m.Code
			if m.Field != "" {
				line += " (" + m.Field + ")"
			}
			if m.InvoiceLine != "" {
				line += " line " + m.InvoiceLine
			}
			line += ": " + m.Text
			if m.Location != "" {
				line += " @ " + m.Location
			}
			if m.Level == "error" {
				errs.WriteString(line + "\n")
			} else {
				other.WriteString(line + "\n")
			}
		}
		tc.SystemOut = other.String()
		switch {
		case l.Error != "":
			s.Errors++
			tc.Error = &failure{Message: l.Error, Type: "ERROR", Body: errs.String()}
		case !l.Accepted:
			s.Failures++
			tc.Failure = &failure{Message: fmt.Sprintf("%s: %d error(s)", l.Verdict, l.Errors), Type: l.Verdict, Body: errs.String()}
		}
		s.Cases = append(s.Cases, tc)
	}
	s.Time = seconds(total)
	out, _ := xml.MarshalIndent(s, "", "  ")
	return append([]byte(xml.Header), append(out, '\n')...)
}

func seconds(ms int64) string { return fmt.Sprintf("%.3f", float64(ms)/1000) }
