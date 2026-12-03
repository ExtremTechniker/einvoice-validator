package report

import (
	"fmt"
	"strconv"
	"strings"
)

// Variants of a report.
const (
	VariantFull  = "full"  // everything: all levels, locations, steps
	VariantShort = "short" // verdict, document, errors only, no locations
	VariantClerk = "clerk" // German, for people processing invoices: by invoice field, no XPath
	VariantKoSIT = "kosit" // HTML: the report of the configuration's report stylesheet (KoSIT layout)
)

// Options select what a rendered report shows. The zero value is the full report.
type Options struct {
	Variant     string // full (default), short, clerk
	MinLevel    string // information (default), warning, error
	NoLocation  bool   // drop XPath locations and line/column
	MaxMessages int    // 0 = all
}

// Validate checks the option values.
func (o Options) Validate() error {
	switch o.Variant {
	case "", VariantFull, VariantShort, VariantClerk, VariantKoSIT:
	default:
		return fmt.Errorf("unknown report variant %q (full, short, clerk, kosit)", o.Variant)
	}
	if levelRank(o.MinLevel) < 0 {
		return fmt.Errorf("unknown level %q (information, warning, error)", o.MinLevel)
	}
	if o.MaxMessages < 0 {
		return fmt.Errorf("max messages must not be negative")
	}
	return nil
}

// ParseOptions reads options from key/value pairs (URL query parameters):
// report, min_level, location (false = NoLocation), max_messages.
func ParseOptions(get func(string) string) (Options, error) {
	o := Options{Variant: get("report"), MinLevel: get("min_level")}
	if v := get("location"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return o, fmt.Errorf("location: %w", err)
		}
		o.NoLocation = !b
	}
	if v := get("max_messages"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return o, fmt.Errorf("max_messages: %w", err)
		}
		o.MaxMessages = n
	}
	return o, o.Validate()
}

func levelRank(l string) int {
	switch strings.ToLower(l) {
	case "", "info", "information":
		return 0
	case "warn", "warning":
		return 1
	case "error":
		return 2
	}
	return -1
}

// effective fills in the variant defaults.
func (o Options) effective() Options {
	if o.Variant == "" {
		o.Variant = VariantFull
	}
	switch o.Variant {
	case VariantShort:
		if o.MinLevel == "" {
			o.MinLevel = "error"
		}
		o.NoLocation = true
	case VariantClerk:
		o.NoLocation = true
	}
	return o
}

// View returns a copy of the report with the messages the options select.
// Counts (Errors, Warnings, Infos) and the verdict stay those of the full
// validation; Omitted says how many messages were left out.
func (r *Report) View(o Options) *Report {
	o = o.effective()
	v := *r
	v.Variant = o.Variant
	min := levelRank(o.MinLevel)
	keep := func(m Message) (Message, bool) {
		if levelRank(m.Level) < min {
			return m, false
		}
		if o.NoLocation {
			m.Location, m.Line, m.Column = "", 0, 0
		}
		return m, true
	}
	v.Messages = nil
	v.Omitted = 0
	kept := map[string]bool{}
	for _, m := range r.Messages {
		m, ok := keep(m)
		if ok && (o.MaxMessages == 0 || len(v.Messages) < o.MaxMessages) {
			v.Messages = append(v.Messages, m)
			kept[m.ID] = true
		} else {
			v.Omitted++
		}
	}
	if v.Messages == nil {
		v.Messages = []Message{}
	}
	v.Steps = make([]Step, len(r.Steps))
	for i, s := range r.Steps {
		s.Messages = nil
		for _, m := range r.Steps[i].Messages {
			if kept[m.ID] {
				m, _ = keep(m)
				s.Messages = append(s.Messages, m)
			}
		}
		v.Steps[i] = s
	}
	return &v
}
