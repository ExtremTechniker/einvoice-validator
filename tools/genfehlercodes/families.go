package main

import (
	"fmt"
	"regexp"
	"strings"
)

// group is a section of the overview: a family of rules with a common origin.
type group struct {
	Slug  string
	Title string
	Intro string
	match *regexp.Regexp
	// Own: the group is listed on its own page (many structural rules)
	// instead of inline on the overview.
	Own bool
}

var groups = []*group{
	{Slug: "xrechnung", Title: "XRechnung (KoSIT): BR-DE, BR-DEX, BR-TMP",
		Intro: "Zusätzliche Regeln der KoSIT für XRechnung 3.0. Sie gelten nur für XRechnungen, z. B. für Rechnungen an öffentliche Auftraggeber, und verlangen unter anderem Leitweg-ID, Kontaktdaten des Verkäufers und Zahlungsangaben.",
		match: regexp.MustCompile(`^BR-(DE|DEX|TMP)-`)},
	{Slug: "peppol", Title: "PEPPOL-Regeln in XRechnung",
		Intro: "Regeln aus PEPPOL BIS Billing 3.0, die die KoSIT in XRechnung übernommen hat: elektronische Adressen, Rechenregeln für Nachlässe und Positionen, keine leeren Elemente.",
		match: regexp.MustCompile(`^PEPPOL-`)},
	{Slug: "en16931", Title: "EN 16931: Pflichtangaben (BR-01 bis BR-65)",
		Intro: "Die Geschäftsregeln der europäischen Norm EN 16931. Sie gelten für jede E-Rechnung nach der Norm, also für XRechnung und für ZUGFeRD ab Profil EN 16931 (Comfort), und betreffen vor allem Pflichtfelder.",
		match: regexp.MustCompile(`^BR-\d+$`)},
	{Slug: "berechnung", Title: "EN 16931: Summen und Abhängigkeiten (BR-CO)",
		Intro: "Rechen- und Konsistenzregeln: Summen der Positionen, Gesamtbeträge, Steuerbeträge und Felder, die sich gegenseitig bedingen oder ausschließen.",
		match: regexp.MustCompile(`^BR-CO-`)},
	{Slug: "umsatzsteuer", Title: "EN 16931: Umsatzsteuerkategorien",
		Intro: "Regeln je Umsatzsteuerkategorie: S (Normalsatz), Z (Nullsatz), E (steuerbefreit), AE (Reverse Charge), K (innergemeinschaftliche Lieferung), G (Ausfuhr), O (nicht steuerbar), L und M (Kanaren, Ceuta und Melilla) sowie B (Split Payment, Italien).",
		match: regexp.MustCompile(`^BR-(S|Z|E|AE|IC|G|O|AF|AG|B)-`)},
	{Slug: "nachkommastellen", Title: "EN 16931: Nachkommastellen (BR-DEC)",
		Intro: "Beträge dürfen höchstens zwei Nachkommastellen haben.",
		match: regexp.MustCompile(`^BR-DEC-`)},
	{Slug: "codelisten", Title: "EN 16931: Codelisten (BR-CL)",
		Intro: "Codes wie Währung, Land, Einheit, Zahlungsart oder Steuerkategorie müssen aus den vorgegebenen Codelisten stammen.",
		match: regexp.MustCompile(`^BR-CL-`)},
	{Slug: "zugferd-extended", Title: "ZUGFeRD EXTENDED (FeRD): BR-FXEXT",
		Intro: "Zusätzliche Regeln von FeRD für das ZUGFeRD-Profil EXTENDED.",
		match: regexp.MustCompile(`^BR-FXEXT`)},
	{Slug: "ubl", Title: "UBL-Syntaxregeln (UBL-SR, UBL-DT, UBL-CR)",
		Intro: "Regeln der EN 16931 für die UBL-Syntax: Elemente, die höchstens einmal vorkommen dürfen (UBL-SR), Datentypen (UBL-DT) und Elemente von UBL 2.1, die die Norm nicht verwendet (UBL-CR). UBL-CR-Meldungen sind meist nur Warnungen.",
		match: regexp.MustCompile(`^UBL-`), Own: true},
	{Slug: "cii", Title: "CII-Syntaxregeln (CII-SR, CII-DT)",
		Intro: "Regeln der EN 16931 für die CII-Syntax (UN/CEFACT Cross Industry Invoice, Grundlage von ZUGFeRD und XRechnung in CII): Elemente, die nicht vorkommen sollen oder höchstens einmal vorkommen dürfen, und Datentypen.",
		match: regexp.MustCompile(`^CII-`), Own: true},
	{Slug: "weitere", Title: "Weitere Regeln", Intro: "Sonstige Regeln.", match: regexp.MustCompile(`.`)},
}

func groupOf(code string) *group {
	for _, g := range groups {
		if g.match.MatchString(code) {
			return g
		}
	}
	return groups[len(groups)-1]
}

// content is the German explanation of a rule in Markdown (see markdown.go).
type content struct {
	Title   string
	Explain string
	Fix     string
}

// vatCategory: rule prefix -> code and German name of the VAT category.
var vatCategory = map[string]struct{ Code, Name, Note string }{
	"S":  {"S", "Normalsatz", "Kategorie S (Standard rated) ist der Regelfall: Umsatzsteuer zum Normalsatz oder ermäßigten Satz, in Deutschland 19 % oder 7 %."},
	"Z":  {"Z", "Nullsatz", "Kategorie Z (Zero rated) steht für steuerpflichtige Umsätze mit 0 % Steuersatz, in Deutschland z. B. für bestimmte Photovoltaikanlagen nach § 12 Abs. 3 UStG."},
	"E":  {"E", "steuerbefreit", "Kategorie E (Exempt from VAT) steht für steuerfreie Umsätze, z. B. nach § 4 UStG. Auch Kleinunternehmer nach § 19 UStG verwenden in der Praxis meist E mit einem Befreiungsgrund."},
	"AE": {"AE", "Reverse Charge", "Kategorie AE (Reverse charge) bedeutet: Die Steuer schuldet der Leistungsempfänger (in Deutschland § 13b UStG). Die Rechnung weist deshalb 0 % Steuer aus."},
	"IC": {"K", "innergemeinschaftliche Lieferung", "Kategorie K (Intra-community supply) steht für steuerfreie innergemeinschaftliche Lieferungen und Leistungen an Unternehmen in einem anderen EU-Land."},
	"G":  {"G", "Ausfuhr außerhalb der EU", "Kategorie G (Export outside the EU) steht für steuerfreie Ausfuhren in Länder außerhalb der EU."},
	"O":  {"O", "nicht steuerbar", "Kategorie O (Not subject to VAT, Services outside scope of tax) steht für Umsätze, die nicht der Umsatzsteuer unterliegen. Eine Rechnung mit Kategorie O darf keine anderen Kategorien enthalten und keine Umsatzsteuer-IDs."},
	"AF": {"L", "IGIC (Kanarische Inseln)", "Kategorie L steht für die kanarische Steuer IGIC, die auf den Kanarischen Inseln an Stelle der Umsatzsteuer erhoben wird."},
	"AG": {"M", "IPSI (Ceuta und Melilla)", "Kategorie M steht für die Steuer IPSI, die in Ceuta und Melilla an Stelle der Umsatzsteuer erhoben wird."},
}

var vatRe = regexp.MustCompile(`^BR-(S|Z|E|AE|IC|G|O|AF|AG)-(\d+)$`)

var where = map[int]struct{ obj, group, catBT, rateBT string }{
	2: {"eine Rechnungsposition", "BG-25", "BT-151", "BT-152"},
	3: {"ein Nachlass auf Dokumentebene", "BG-20", "BT-95", "BT-96"},
	4: {"ein Zuschlag auf Dokumentebene", "BG-21", "BT-102", "BT-103"},
}

// vatContent writes the explanation of a VAT category rule BR-<cat>-<nn>
// from the rule number and the conditions in the rule text.
func vatContent(code, text string) (content, bool) {
	m := vatRe.FindStringSubmatch(code)
	if m == nil {
		return content{}, false
	}
	cat := vatCategory[m[1]]
	n, _ := num(m[2])
	c := cat.Code
	label := fmt.Sprintf("Kategorie %s, %s", c, cat.Name)
	place := map[int]string{2: "Rechnungsposition", 3: "Nachlass", 4: "Zuschlag", 5: "Rechnungsposition", 6: "Nachlass", 7: "Zuschlag"}[n]
	t := strings.ToLower(text)
	var r content
	switch {
	case n == 1:
		count := "mindestens einen"
		if strings.Contains(t, "exactly one") {
			count = "genau einen"
		}
		r.Title = fmt.Sprintf("Steueraufschlüsselung fehlt (%s)", label)
		r.Explain = fmt.Sprintf("Mindestens eine Rechnungsposition (BT-151), ein Nachlass (BT-95) oder ein Zuschlag (BT-102) auf Dokumentebene verwendet die Umsatzsteuerkategorie `%s`. Dann muss die Umsatzsteueraufschlüsselung (BG-23) %s Eintrag mit der Kategorie `%s` (BT-118) enthalten.\n\n%s", c, count, c, cat.Note)
		r.Fix = fmt.Sprintf("- Für jede Steuerkategorie, die in Positionen, Nachlässen oder Zuschlägen vorkommt, einen Eintrag in der Steueraufschlüsselung (BG-23) anlegen: Kategorie (BT-118), Steuersatz (BT-119), Bemessungsgrundlage (BT-116) und Steuerbetrag (BT-117).\n- Prüfen, ob die Kategorie in der Position richtig ist. Häufig ist in der Position `%s` eingetragen, in der Aufschlüsselung aber eine andere Kategorie, etwa `S`.", c)
		if count == "genau einen" {
			r.Fix += fmt.Sprintf("\n- Gibt es mehrere Einträge mit `%s`, diese zu einem zusammenfassen.", c)
		}
	case n >= 2 && n <= 4:
		w := where[n]
		if strings.Contains(t, "shall not contain") {
			r.Title = fmt.Sprintf("Umsatzsteuer-ID nicht erlaubt (Kategorie %s, %s)", c, place)
			r.Explain = fmt.Sprintf("Wenn %s (%s) die Kategorie `%s` hat, darf die Rechnung weder die USt-ID des Verkäufers (BT-31) noch die USt-ID des Steuervertreters (BT-63) noch die USt-ID des Käufers (BT-48) enthalten.\n\n%s", w.obj, w.catBT, c, cat.Note)
			r.Fix = "- Die Umsatzsteuer-IDs (BT-31, BT-63, BT-48) aus der Rechnung entfernen. Die Steuernummer des Verkäufers (BT-32) ist weiterhin möglich.\n- Prüfen, ob `O` wirklich die richtige Kategorie ist. Für steuerfreie Umsätze ist meist `E`, für Reverse Charge `AE`, für innergemeinschaftliche Lieferungen `K` richtig."
			break
		}
		seller := idList(t, []string{"bt-31", "bt-32", "bt-63"}, map[string]string{
			"bt-31": "die USt-ID des Verkäufers (BT-31)", "bt-32": "die Steuernummer des Verkäufers (BT-32)", "bt-63": "die USt-ID des Steuervertreters (BT-63)"})
		buyer := idList(t, []string{"bt-48", "bt-47"}, map[string]string{
			"bt-48": "die USt-ID des Käufers (BT-48)", "bt-47": "die Registernummer des Käufers (BT-47)"})
		r.Title = fmt.Sprintf("Steuer-ID des Verkäufers fehlt (Kategorie %s, %s)", c, place)
		need := seller
		if buyer != "" {
			r.Title = fmt.Sprintf("Steuer-IDs von Verkäufer und Käufer fehlen (Kategorie %s, %s)", c, place)
			need = seller + " und außerdem " + buyer
		}
		r.Explain = fmt.Sprintf("Wenn %s (%s) die Kategorie `%s` hat, muss die Rechnung %s enthalten.\n\n%s", w.obj, w.catBT, c, need, cat.Note)
		r.Fix = "- Die USt-ID des Verkäufers (BT-31, z. B. `DE123456789`) oder seine Steuernummer (BT-32) in den Stammdaten hinterlegen, damit sie in die Rechnung geschrieben wird."
		if buyer != "" {
			r.Fix += "\n- Die USt-ID des Käufers (BT-48) angeben. Bei Reverse Charge und innergemeinschaftlichen Lieferungen ist sie ohnehin Pflichtangabe auf der Rechnung."
		}
		r.Fix += "\n- In UBL steht die USt-ID in `cac:PartyTaxScheme/cbc:CompanyID` mit `cac:TaxScheme/cbc:ID` = `VAT`, in CII in `ram:SpecifiedTaxRegistration/ram:ID` mit `schemeID=\"VA\"`, die Steuernummer mit `schemeID=\"FC\"`."
	case n >= 5 && n <= 7:
		w := where[n-3]
		var rule, short string
		switch {
		case strings.Contains(t, "shall not contain"):
			rule, short = "darf keinen Steuersatz enthalten", "Steuersatz nicht erlaubt"
		case strings.Contains(t, "0 (zero) or greater"):
			rule, short = "muss einen Steuersatz von 0 oder größer haben", "Steuersatz fehlt oder ist negativ"
		case strings.Contains(t, "greater than"):
			rule, short = "muss einen Steuersatz größer als 0 haben", "Steuersatz muss größer als 0 sein"
		default:
			rule, short = "muss den Steuersatz 0 haben", "Steuersatz muss 0 sein"
		}
		r.Title = fmt.Sprintf("%s (Kategorie %s, %s)", short, c, place)
		r.Explain = fmt.Sprintf("Wenn %s die Steuerkategorie `%s` (%s) hat, %s (%s).\n\n%s", w.obj, c, w.catBT, rule, w.rateBT, cat.Note)
		switch {
		case strings.HasPrefix(rule, "darf keinen"):
			r.Fix = fmt.Sprintf("- Den Steuersatz (%s) bei dieser Kategorie ganz weglassen, auch nicht `0` eintragen.", w.rateBT)
		case strings.Contains(rule, "größer als 0"):
			r.Fix = fmt.Sprintf("- Den Steuersatz in %s eintragen, z. B. `19` oder `7` (Prozent, ohne %%-Zeichen).\n- Ist der Umsatz tatsächlich steuerfrei oder Reverse Charge, ist `S` die falsche Kategorie: dann `E`, `AE`, `K`, `G` oder `Z` verwenden.", w.rateBT)
		case strings.Contains(rule, "0 oder größer"):
			r.Fix = fmt.Sprintf("- Den Steuersatz in %s angeben.", w.rateBT)
		default:
			r.Fix = fmt.Sprintf("- Den Steuersatz in %s auf `0` setzen.\n- Fällt doch Umsatzsteuer an, ist die Kategorie falsch: dann `S` mit dem Steuersatz verwenden.", w.rateBT)
		}
	case n == 8:
		r.Title = fmt.Sprintf("Bemessungsgrundlage stimmt nicht (%s)", label)
		per := ""
		if strings.Contains(t, "for each different value") {
			per = "Das gilt je Steuersatz: "
		}
		r.Explain = fmt.Sprintf("%sDie Bemessungsgrundlage (BT-116) im Eintrag der Steueraufschlüsselung mit Kategorie `%s` muss genau der Summe der Nettobeträge aller Positionen (BT-131) dieser Kategorie entsprechen, abzüglich der Nachlässe (BT-92) und zuzüglich der Zuschläge (BT-99) auf Dokumentebene mit derselben Kategorie.\n\n%s", per, c, cat.Note)
		r.Fix = "- Die Bemessungsgrundlage aus den gerundeten Positionsbeträgen berechnen, nicht aus ungerundeten Zwischenwerten.\n- Nachlässe und Zuschläge auf Dokumentebene der richtigen Kategorie und dem richtigen Steuersatz zuordnen (BT-95/BT-96 bzw. BT-102/BT-103).\n- Prüfen, ob eine Position versehentlich eine andere Kategorie oder einen anderen Steuersatz hat als ihr Eintrag in der Aufschlüsselung."
		if per != "" {
			r.Fix += "\n- Für jeden Steuersatz (z. B. 19 % und 7 %) einen eigenen Eintrag in der Aufschlüsselung anlegen."
		}
	case n == 9:
		if strings.Contains(t, "multiplied") {
			r.Title = fmt.Sprintf("Steuerbetrag stimmt nicht (%s)", label)
			r.Explain = fmt.Sprintf("Der Steuerbetrag (BT-117) im Eintrag der Steueraufschlüsselung mit Kategorie `%s` muss der Bemessungsgrundlage (BT-116) mal dem Steuersatz (BT-119) entsprechen, kaufmännisch auf zwei Nachkommastellen gerundet.\n\n%s", c, cat.Note)
			r.Fix = "- Den Steuerbetrag je Steuersatz aus der Bemessungsgrundlage berechnen: `BT-117 = round(BT-116 × BT-119 / 100, 2)`.\n- Nicht die Steuerbeträge der einzelnen Positionen aufsummieren: Die Summe gerundeter Einzelbeträge weicht oft um einen Cent ab."
		} else {
			r.Title = fmt.Sprintf("Steuerbetrag muss 0 sein (%s)", label)
			r.Explain = fmt.Sprintf("Bei der Kategorie `%s` fällt keine Umsatzsteuer an. Der Steuerbetrag (BT-117) im Eintrag der Steueraufschlüsselung muss deshalb `0` sein.\n\n%s", c, cat.Note)
			r.Fix = fmt.Sprintf("- Den Steuerbetrag (BT-117) auf `0.00` setzen.\n- Wird doch Steuer berechnet, ist die Kategorie `%s` falsch, meist ist dann `S` richtig.", c)
		}
	case n == 10:
		if strings.Contains(t, "shall not have") {
			r.Title = fmt.Sprintf("Befreiungsgrund nicht erlaubt (%s)", label)
			r.Explain = fmt.Sprintf("Ein Eintrag der Steueraufschlüsselung mit Kategorie `%s` darf weder einen Befreiungsgrund als Text (BT-120) noch als Code (BT-121) enthalten, denn der Umsatz ist nicht steuerbefreit.\n\n%s", c, cat.Note)
			r.Fix = "- BT-120 und BT-121 in diesem Eintrag weglassen.\n- Ist der Umsatz tatsächlich steuerbefreit, die passende Kategorie wählen (`E`, `AE`, `K`, `G` oder `O`)."
		} else {
			r.Title = fmt.Sprintf("Befreiungsgrund fehlt (%s)", label)
			r.Explain = fmt.Sprintf("Ein Eintrag der Steueraufschlüsselung mit Kategorie `%s` muss begründen, warum keine Umsatzsteuer berechnet wird: mit einem Befreiungsgrund als Text (BT-120) oder als Code aus der VATEX-Codeliste (BT-121).\n\n%s", c, cat.Note)
			code := map[string]string{"AE": "VATEX-EU-AE", "K": "VATEX-EU-IC", "G": "VATEX-EU-G", "O": "VATEX-EU-O"}[c]
			r.Fix = "- Einen Befreiungsgrund als Text in BT-120 angeben, z. B. den Hinweis auf die Vorschrift, nach der der Umsatz steuerfrei ist."
			if code != "" {
				r.Fix += fmt.Sprintf("\n- Oder den Code `%s` in BT-121 angeben.", code)
			} else {
				r.Fix += "\n- Oder einen passenden Code der VATEX-Liste in BT-121 angeben (z. B. `VATEX-EU-132` für Befreiungen nach Art. 132 der MwSt-Richtlinie)."
			}
			r.Fix += "\n- In UBL: `cac:TaxCategory/cbc:TaxExemptionReason` bzw. `cbc:TaxExemptionReasonCode`. In CII: `ram:ApplicableTradeTax/ram:ExemptionReason` bzw. `ram:ExemptionReasonCode`."
		}
	default:
		return content{}, false
	}
	return r, true
}

// idList joins the descriptions of the BTs that occur in t with "oder".
func idList(t string, order []string, desc map[string]string) string {
	var parts []string
	for _, id := range order {
		if strings.Contains(t, "("+id+")") {
			parts = append(parts, desc[id])
		}
	}
	switch len(parts) {
	case 0:
		return ""
	case 1:
		return parts[0]
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " oder " + parts[len(parts)-1]
}

var decRe = regexp.MustCompile(`for the (.+?) \((BT-\d+)\) is (\d)`)

func decContent(code, text string) (content, bool) {
	if !strings.HasPrefix(code, "BR-DEC-") {
		return content{}, false
	}
	m := decRe.FindStringSubmatch(text)
	if m == nil {
		return content{}, false
	}
	return content{
		Title:   fmt.Sprintf("Zu viele Nachkommastellen in %s (%s)", m[2], m[1]),
		Explain: fmt.Sprintf("Der Betrag in %s (%s) darf höchstens %s Nachkommastellen haben. Die EN 16931 erlaubt bei Beträgen keine Bruchteile von Cents. Mehr Nachkommastellen sind nur bei Preisen (BT-146, BT-148) und Mengen erlaubt.", m[2], m[1], m[3]),
		Fix: fmt.Sprintf("- Den Betrag vor dem Schreiben der Rechnung kaufmännisch auf %s Nachkommastellen runden, z. B. `119.00` statt `118.999`.\n", m[3]) +
			"- Summen und Steuerbeträge aus den bereits gerundeten Werten berechnen, sonst passen die Rechenregeln (BR-CO-10 bis BR-CO-16) nicht mehr.\n" +
			"- Häufige Ursache: Der Export schreibt den internen Wert mit voller Genauigkeit (Gleitkommazahl) statt des gerundeten Rechnungsbetrags.",
	}, true
}

var (
	ublCRRe    = regexp.MustCompile(`^A UBL (?:invoice|credit note) (?:should|shall) not include (?:the |a |an )?(.+?)\.?$`)
	camelRe    = regexp.MustCompile(`^[A-Z][A-Za-z]*( [A-Z][A-Za-z]*)*$`)
	notPresent = regexp.MustCompile(`^(.+?) ?(?:should not be present|shall not be used)\.?$`)
	onceRe     = regexp.MustCompile(`^(.+?) (?:shall|should|must) (?:occur|exist) (?:at most|maximum) once(.*?)\.?$`)
	onlyOneRe  = regexp.MustCompile(`^Only one (.+?) (?:should|shall) be present(?: \((.+)\))?\.?$`)
	exactlyRe  = regexp.MustCompile(`^(.+?) must exist exactly once\.?$`)
)

// syntaxContent explains the structural rules of the UBL and CII syntax bindings.
func syntaxContent(code, text string, contexts, tests []string, levels map[string]bool) (content, bool) {
	if !regexp.MustCompile(`^(UBL|CII)-(CR|SR|DT)-`).MatchString(code) {
		return content{}, false
	}
	syntax := "UBL"
	if strings.HasPrefix(code, "CII") {
		syntax = "CII"
	}
	severity := "Meist ist das nur eine Warnung: Die Rechnung wird deswegen nicht abgelehnt, sollte aber bereinigt werden."
	if levels["error"] && !levels["warning"] && !levels["information"] {
		severity = "Das ist ein Fehler: Die Rechnung wird abgelehnt, bis das Element entfernt ist."
	} else if levels["error"] {
		severity = "Je nach Prüfszenario ist das eine Warnung oder ein Fehler (siehe Tabelle unten)."
	} else if !levels["warning"] && levels["information"] {
		severity = "Das ist nur ein Hinweis: Die Rechnung wird deswegen nicht abgelehnt."
	}
	loc := ""
	if len(contexts) > 0 {
		loc = fmt.Sprintf(" Geprüft wird im Element `%s`.", contexts[0])
	}
	if m := ublCRRe.FindStringSubmatch(text); m != nil && !strings.Contains(text, "simultaneously") {
		el := m[1]
		if camelRe.MatchString(el) {
			el = strings.ReplaceAll(el, " ", "/")
		}
		return content{
			Title:   fmt.Sprintf("UBL-Element %s ist in EN 16931 nicht vorgesehen", el),
			Explain: fmt.Sprintf("Die Rechnung enthält das UBL-Element `%s`. UBL 2.1 kennt dieses Element, die EN 16931 verwendet aber nur einen Teil von UBL. Was darin steht, gehört nicht zum Datenmodell der Norm und wird vom Empfänger in der Regel nicht verarbeitet.\n\n%s", el, severity),
			Fix: fmt.Sprintf("- Das Element `%s` beim Erzeugen der Rechnung weglassen. Oft schreibt die Software Felder aus einer allgemeinen UBL-Vorlage mit.\n", el) +
				"- Wird die Information wirklich gebraucht, ein Feld der EN 16931 verwenden, etwa eine Bemerkung (BT-22) oder ein Zusatzdokument (BG-24).\n" +
				"- Ist es nur eine Warnung und die Rechnung sonst in Ordnung, kann sie so verschickt werden.",
		}, true
	}
	if m := exactlyRe.FindStringSubmatch(text); m != nil {
		full, _ := elementPath(contexts, nil)
		return content{
			Title:   fmt.Sprintf("%s muss genau einmal vorkommen", m[1]),
			Explain: fmt.Sprintf("Das Element `%s` muss in `%s` genau einmal vorhanden sein: Es darf weder fehlen noch doppelt vorkommen.\n\n%s", m[1], full, severity),
			Fix:     fmt.Sprintf("- Prüfen, ob `%s` fehlt oder mehrfach geschrieben wird, und es genau einmal übermitteln.\n- Beim Zusammenbau der Rechnung aus Vorlagen entstehen leicht doppelte Elemente.", m[1]),
		}, true
	}
	if m := onlyOneRe.FindStringSubmatch(text); m != nil {
		extra := ""
		if m[2] != "" {
			extra = " Gemeint ist: " + m[2] + "."
		}
		return content{
			Title:   fmt.Sprintf("Nur ein %s erlaubt", m[1]),
			Explain: fmt.Sprintf("In der %s-Darstellung der Rechnung darf %s an dieser Stelle nur einmal vorkommen.%s%s\n\n%s", syntax, quoteName(m[1]), extra, loc, severity),
			Fix:     "- Das doppelte Element entfernen und nur einen Wert übermitteln.\n- Mehrere Angaben zu einem Wert zusammenfassen oder auf die dafür vorgesehenen Felder verteilen.",
		}, true
	}
	if m := onceRe.FindStringSubmatch(text); m != nil {
		return content{
			Title:   fmt.Sprintf("%s darf höchstens einmal vorkommen", m[1]),
			Explain: fmt.Sprintf("In der %s-Darstellung der Rechnung darf %s nur einmal vorkommen.%s Die EN 16931 sieht für dieses Feld genau einen Wert vor; ein zweites Vorkommen könnte der Empfänger nicht eindeutig zuordnen.\n\n%s", syntax, quoteName(m[1]), loc, strings.Replace(severity, "Element entfernt ist", "doppelte Element entfernt ist", 1)),
			Fix:     "- Das doppelte Element entfernen und nur einen Wert übermitteln.\n- Mehrere Angaben, etwa mehrere Bemerkungen oder Referenzen, in die dafür vorgesehenen wiederholbaren Felder schreiben oder zu einem Text zusammenfassen.",
		}, true
	}
	if m := notPresent.FindStringSubmatch(text); m != nil {
		full, parent := elementPath(contexts, tests)
		if full != "" {
			loc = fmt.Sprintf(" Betroffen ist `%s`.", full)
		}
		if parent != "" {
			parent = " in " + parent
		}
		return content{
			Title:   fmt.Sprintf("%s-Element %s%s ist in EN 16931 nicht vorgesehen", syntax, m[1], parent),
			Explain: fmt.Sprintf("Die Rechnung enthält `%s` an einer Stelle, an der die EN 16931 es nicht verwendet.%s Die %s-Syntax kennt das Element, die Norm nutzt aber nur einen Teil davon. Der Inhalt wird vom Empfänger in der Regel nicht verarbeitet.\n\n%s", m[1], loc, syntax, severity),
			Fix: fmt.Sprintf("- `%s` an dieser Stelle beim Erzeugen der Rechnung weglassen.\n", m[1]) +
				"- Wird die Information gebraucht, ein Feld der EN 16931 verwenden, etwa eine Bemerkung (BT-22).\n" +
				"- Bei ZUGFeRD: Das Element ist evtl. nur im Profil EXTENDED zulässig. Für XRechnung oder das Profil EN 16931 muss es weg.",
		}, true
	}
	return content{}, false
}

var (
	notTestRe = regexp.MustCompile(`^not\(([A-Za-z0-9:/@]+)\)$`)
	stepRe    = regexp.MustCompile(`^(?:[A-Za-z]+:)?([A-Za-z]+)`)
)

// elementPath combines the rule context and a test "not(a/b/c)" into the
// path of the element that should not be present, and names its parent
// steps for the title (e.g. "SellerTradeParty/DefinedTradeContact").
func elementPath(contexts, tests []string) (full, parent string) {
	if len(contexts) == 0 {
		return "", ""
	}
	ctx := contexts[0]
	if i := strings.LastIndex(ctx, "|"); i >= 0 {
		ctx = strings.TrimSpace(ctx[i+1:])
	}
	full = ctx
	if len(tests) > 0 {
		if m := notTestRe.FindStringSubmatch(tests[0]); m != nil {
			full = strings.TrimRight(ctx, "/") + "/" + m[1]
		}
	}
	var names []string
	for _, step := range strings.Split(full, "/") {
		if m := stepRe.FindStringSubmatch(step); m != nil {
			names = append(names, m[1])
		}
	}
	if len(names) >= 2 {
		parents := names[:len(names)-1]
		if len(parents) > 2 {
			parents = parents[len(parents)-2:]
		}
		parent = strings.Join(parents, "/")
	}
	return full, parent
}

func quoteName(s string) string { return "„" + s + "“" }

// genericContent is used for rules without a hand-written explanation.
func genericContent(code, text string, sets []string) content {
	title := text
	if len([]rune(title)) > 80 {
		r := []rune(title)
		cut := 80
		for cut > 40 && r[cut] != ' ' {
			cut--
		}
		title = string(r[:cut]) + " …"
	}
	return content{
		Title:   title,
		Explain: fmt.Sprintf("Die Regel %s gehört zu %s. Was sie verlangt, steht im Regeltext oben; die betroffenen Rechnungsfelder sind unten aufgeführt.", code, strings.Join(sets, ", ")),
		Fix:     "- Im Prüfbericht die Fundstelle ansehen: Pfad bzw. Zeile zeigen, welches Element betroffen ist.\n- Die genannten Felder (BT/BG) in der Rechnungssoftware prüfen und korrigieren.\n- Die Rechnung erneut prüfen.",
	}
}
