package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

// assertion is one svrl:failed-assert or svrl:successful-report of a
// compiled Schematron XSLT.
type assertion struct {
	id      string
	file    string // path inside the configuration
	flag    string
	context string
	test    string
	text    string
}

// scenario is a <scenario> of a scenarios.xml with the Schematron files it runs.
type scenario struct {
	name   string
	files  map[string]bool
	custom map[string]string // code -> level (customLevel)
}

const scenariosNS = "http://www.xoev.de/de/validator/framework/1/scenarios"

// loadConfig reads scenarios.xml of a configuration and all Schematron XSLTs
// its scenarios use (following xsl:import / xsl:include).
func loadConfig(fsys fs.FS) ([]*scenario, map[string][]assertion, error) {
	data, err := fs.ReadFile(fsys, "scenarios.xml")
	if err != nil {
		return nil, nil, err
	}
	var doc struct {
		Scenarios []struct {
			Name      string   `xml:"name"`
			Locations []string `xml:"validateWithSchematron>resource>location"`
			Custom    []struct {
				Level string `xml:"level,attr"`
				Code  string `xml:",chardata"`
			} `xml:"createReport>customLevel"`
		} `xml:"scenario"`
	}
	if err := xml.Unmarshal(data, &doc); err != nil {
		return nil, nil, fmt.Errorf("scenarios.xml: %w", err)
	}
	byFile := map[string][]assertion{}
	var scenarios []*scenario
	for _, s := range doc.Scenarios {
		sc := &scenario{name: strings.TrimSpace(s.Name), files: map[string]bool{}, custom: map[string]string{}}
		for _, c := range s.Custom {
			sc.custom[strings.TrimSpace(c.Code)] = c.Level
		}
		for _, loc := range s.Locations {
			if err := readXSLT(fsys, path.Clean(strings.TrimSpace(loc)), sc.files, byFile); err != nil {
				return nil, nil, err
			}
		}
		scenarios = append(scenarios, sc)
	}
	return scenarios, byFile, nil
}

const (
	xslNS  = "http://www.w3.org/1999/XSL/Transform"
	svrlNS = "http://purl.oclc.org/dsdl/svrl"
)

// readXSLT collects the assertions of file and of the stylesheets it imports.
// Every file that contains assertions is added to used.
func readXSLT(fsys fs.FS, file string, used map[string]bool, byFile map[string][]assertion) error {
	if _, done := byFile[file]; done {
		if len(byFile[file]) > 0 {
			used[file] = true
		}
		return nil
	}
	byFile[file] = nil
	f, err := fsys.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	dec := xml.NewDecoder(f)
	var (
		contexts []string // xsl:template/@match stack ("" for templates without match)
		cur      *assertion
		attrName string // name of the xsl:attribute being read inside an assertion
		attrBuf  strings.Builder
		inText   int
		textBuf  strings.Builder
		imports  []string
		found    []assertion
	)
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch {
			case t.Name.Space == xslNS && t.Name.Local == "template":
				contexts = append(contexts, attr(t, "match"))
			case t.Name.Space == xslNS && (t.Name.Local == "import" || t.Name.Local == "include"):
				imports = append(imports, path.Join(path.Dir(file), attr(t, "href")))
			case t.Name.Space == svrlNS && (t.Name.Local == "failed-assert" || t.Name.Local == "successful-report"):
				cur = &assertion{id: attr(t, "id"), file: file, flag: attr(t, "flag"), test: attr(t, "test")}
				for i := len(contexts) - 1; i >= 0; i-- {
					if contexts[i] != "" {
						cur.context = contexts[i]
						break
					}
				}
			case cur != nil && t.Name.Space == xslNS && t.Name.Local == "attribute":
				attrName = attr(t, "name")
				attrBuf.Reset()
			case cur != nil && t.Name.Space == svrlNS && t.Name.Local == "text":
				inText++
			}
		case xml.CharData:
			if attrName != "" {
				attrBuf.Write(t)
			} else if inText > 0 {
				textBuf.Write(t)
			}
		case xml.EndElement:
			switch {
			case t.Name.Space == xslNS && t.Name.Local == "template":
				contexts = contexts[:len(contexts)-1]
			case cur != nil && t.Name.Space == xslNS && t.Name.Local == "attribute":
				v := strings.TrimSpace(attrBuf.String())
				switch attrName {
				case "id":
					cur.id = v
				case "flag":
					cur.flag = v
				case "test":
					cur.test = v
				}
				attrName = ""
			case cur != nil && t.Name.Space == svrlNS && t.Name.Local == "text":
				inText--
			case cur != nil && t.Name.Space == svrlNS && (t.Name.Local == "failed-assert" || t.Name.Local == "successful-report"):
				cur.text = normSpace(textBuf.String())
				cur.context = normSpace(cur.context)
				cur.test = normSpace(cur.test)
				textBuf.Reset()
				found = append(found, *cur)
				cur = nil
			}
		}
	}
	byFile[file] = found
	if len(found) > 0 {
		used[file] = true
	}
	for _, imp := range imports {
		if err := readXSLT(fsys, imp, used, byFile); err != nil {
			return err
		}
	}
	return nil
}

func attr(t xml.StartElement, name string) string {
	for _, a := range t.Attr {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func normSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// ruleSet names the published rule set an XSLT file belongs to.
func ruleSet(file string) (name, publisher string) {
	base := path.Base(file)
	switch {
	case strings.HasPrefix(base, "EN16931-UBL"):
		return "EN 16931 (UBL)", "CEN"
	case strings.HasPrefix(base, "EN16931-CII"):
		return "EN 16931 (CII)", "CEN"
	case strings.HasPrefix(base, "XRechnung-UBL"):
		return "XRechnung 3.0.2 (UBL)", "KoSIT"
	case strings.HasPrefix(base, "XRechnung-CII"):
		return "XRechnung 3.0.2 (CII)", "KoSIT"
	case strings.HasPrefix(base, "FACTUR-X_"):
		p := strings.TrimSuffix(strings.TrimPrefix(base, "FACTUR-X_"), path.Ext(base))
		switch p {
		case "BASIC-WL":
			p = "BASIC WL"
		case "EN16931":
			p = "EN 16931 (Comfort)"
		}
		return "ZUGFeRD 2.5.2 " + p, "FeRD"
	}
	return base, ""
}

func syntaxOf(file string) string {
	if strings.Contains(path.Base(file), "UBL") {
		return "UBL"
	}
	return "CII"
}

func level(flag string) string {
	switch strings.ToLower(flag) {
	case "warning", "warn":
		return "warning"
	case "information", "info":
		return "information"
	}
	return "error"
}

var levelOrder = map[string]int{"error": 0, "warning": 1, "information": 2}

// skipCode reports codes that get no page: assertions without ID and the
// generated structure checks of the FeRD Schematron (FX-SCH-A-…), which
// name the element in the message itself.
func skipCode(code string) bool {
	return code == "" || strings.HasPrefix(code, "FX-SCH-")
}

var codePrefix = regexp.MustCompile(`^\[[^\]]+\]\s*-?\s*`)

// ruleText removes the leading "[CODE]-" from a rule message.
func ruleText(s string) string { return strings.TrimSpace(codePrefix.ReplaceAllString(s, "")) }

// naturalLess sorts codes with numbers in numeric order (BR-2 < BR-10).
func naturalLess(a, b string) bool {
	ca, cb := chunks(a), chunks(b)
	for i := 0; i < len(ca) && i < len(cb); i++ {
		x, y := ca[i], cb[i]
		if x == y {
			continue
		}
		nx, okx := num(x)
		ny, oky := num(y)
		if okx && oky {
			if nx != ny {
				return nx < ny
			}
			return len(x) < len(y)
		}
		return x < y
	}
	return len(ca) < len(cb)
}

var chunkRe = regexp.MustCompile(`\d+|\D+`)

func chunks(s string) []string { return chunkRe.FindAllString(s, -1) }

func num(s string) (int, bool) {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, s != ""
}
