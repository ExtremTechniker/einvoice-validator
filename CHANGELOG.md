# Changelog

Alle nennenswerten Änderungen. Format nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/),
Versionen nach [Semantic Versioning](https://semver.org/lang/de/).

Für ein Release: die Einträge unter *Unveröffentlicht* in einen Abschnitt `## [X.Y.Z] - JJJJ-MM-TT`
verschieben, Link unten ergänzen, committen und dann `vX.Y.Z` taggen. Der Release-Job in
`.github/workflows/ci.yml` nimmt diesen Abschnitt als Release-Notes und bricht ab, wenn er fehlt.
Für eine Vorabversion nur `vX.Y.Z-rc.N` taggen: Release-Notes sind dann die Einträge unter
*Unveröffentlicht*, und sie gilt weder auf GitHub noch für die Website als aktuelle Version.

## [Unveröffentlicht]

## [1.2.0] - 2027-01-04

### Geändert

- Die Website rechnungsprüfer.eu (`site/`, `tools/gensite`, `tools/genfehlercodes`) liegt jetzt in
  einem eigenen Repository. Der WebAssembly-Einstieg `cmd/wasm` bleibt hier.
- ZUGFeRD 2.6.0 / Factur-X 1.10.0 (FeRD-Release vom 08.12.2026, gültig ab 04.01.2027) ersetzt
  2.5.2 / 1.09.2. Rechnungen nach 2.5.2 bleiben gültig: Die Kennungen (BT-24) sind dieselben, und
  alle Beispiele des FeRD-Pakets bekommen dieselben Meldungen wie bisher. Strenger sind einzelne
  Regeln, vor allem BR-50/BR-61 (Überweisung ganz ohne Konto) und BR-CO-03; neu als Warnung ist
  BR-CO-25 (weder Fälligkeitsdatum noch Zahlungsbedingungen). Die Szenarien heißen jetzt
  „ZUGFeRD 2.6.0/Factur-X 1.10.0 - …“; wer den Namen auswertet, muss ihn anpassen.
- Regeln für IGIC und IPSI heißen im ZUGFeRD-Regelwerk BR-IG-… und BR-IP-… (bisher BR-AF-…, BR-AG-…).
- Container-Image: `latest` ist jetzt das neueste stabile Release statt des neuesten Builds von
  `main`; diesen gibt es weiter als `main`. Tags `sha-…` entfallen, ältere Builds von `main` werden
  nach 2 Monaten gelöscht. Versions-Tags bleiben dauerhaft.

### Hinzugefügt

- Profil EXTENDED: alter und neuer Preis (BT-X-617, BT-X-618), effektiver Nettopreis (BT-X-623),
  Preise und Beträge inklusive USt., mehrere vorausgegangene Rechnungen je Position.

## [1.1.1] - 2026-12-08

### Hinzugefügt

- Website: Seiten „ZUGFeRD-Validator“, „XRechnung-Validator“ (jeweils mit Prüfoberfläche,
  Profilen bzw. Varianten, typischen Fehlern und Beispielen) und „XRechnung oder ZUGFeRD“
  (Vergleich und Entscheidungshilfe), nur auf Deutsch, verlinkt aus allen Fußzeilen und den
  Formate-Karten der Startseite, in Sitemap und `llms.txt`.
- Website: FAQ „E-Rechnung online kostenlos prüfen“ auf der Startseite; XRechnung-Viewer nennt
  E-Rechnung allgemein und erklärt, wie man eine ZUGFeRD-Rechnung öffnet.
- Website: Ratgeber „E-Rechnung für Kleinunternehmer“ (Empfangspflicht seit 2025, keine
  Ausstellungspflicht nach § 34a UStDV, E-Mail-Postfach genügt, kostenlos lesen, prüfen und
  aufbewahren) mit Prüfoberfläche, nur auf Deutsch, verlinkt aus allen Fußzeilen, in Sitemap und
  `llms.txt`.
- Website: Seite „So sieht eine E-Rechnung aus“ (Beispielrechnung als Ansicht und als
  gekürztes XML mit BT-Nummern, Pflichtangaben, XRechnung und ZUGFeRD im Vergleich,
  Beispiel-XML zum Herunterladen) mit Prüfoberfläche, nur auf Deutsch, verlinkt aus allen
  Fußzeilen, in Sitemap und `llms.txt`.
- Website: „Was ist eine XRechnung?“ und die Meldung „Schematron-Validierung … fehlgeschlagen“
  auf der XRechnung-Validator-Seite, „Was ist ZUGFeRD?“ und woran man eine ZUGFeRD-Rechnung
  erkennt auf der ZUGFeRD-Validator-Seite, weitere FAQ auf der Vergleichsseite und im
  XRechnung-Viewer.
- Website: Lizenzhinweis zu CEN/DIN (Pflicht laut FeRD), Haftungs- und Markenhinweis sowie
  „keine Steuer- oder Rechtsberatung, Stand Dezember 2026“ auf allen neuen Ratgeber- und
  Validatorseiten, im XRechnung-Viewer und auf der KoSIT-Vergleichsseite; absolute Aussagen
  (identischer Prüfbericht, E-Rechnung nach § 14 UStG) belegt bzw. der BMF-Auffassung zugeordnet.
- Website: Navigationsleiste unter dem Kopf auf allen Seiten mit den wichtigsten Unterseiten
  (Validatoren, Viewer, Beispiel, Vergleich, Kleinunternehmer, Fehlercodes, Leitweg-ID,
  KoSIT-Vergleich), aktuelle Seite markiert, mobil seitlich scrollbar; Startseite mit
  `alternateName` und Organisation samt Logo im strukturierten Markup (Seitenname und Sitelinks).

## [1.1.0] - 2026-12-08

### Hinzugefügt

- Website: mehrsprachig. Die Seiten entstehen beim Bauen (`tools/gensite`) aus Vorlagen
  (`site/pages/`) und Texten je Sprache (`site/i18n/`); Deutsch bleibt unter `/`, Englisch ist
  neu unter `/en/` (Startseite, App mit Rechnungs- und Expertenansicht, Impressum, Datenschutzerklärung, Fehler
  melden und Prüfoberfläche übersetzt; maßgeblich bleiben Impressum und Datenschutzerklärung auf
  Deutsch; der Prüfbericht selbst und der XRechnung-Viewer vorerst nur auf Deutsch; eine Seite,
  deren Hauptinhalt nicht übersetzt ist, wird `noindex` mit canonical auf die deutsche Fassung).
  Sprachumschalter in
  Kopf- und Fußzeile, `hreflang`-Links, Sitemap je Sprache (`sitemap.xml` ist jetzt ein Index),
  App-Manifest je Sprache, Offline-Kopie der App in allen freigeschalteten Sprachen. Spanisch,
  Italienisch und Französisch sind als Entwurf angelegt (gebaut, aber `noindex` und nicht
  verlinkt). Wie man Texte und Sprachen ergänzt, steht in der README unter „Sprachen und Texte“.
  Die übrigen Seiten (XRechnung-Viewer, KoSIT-Vergleich, Leitweg-ID, XML-Vergleich,
  Fehlercodes) gibt es vorerst nur auf Deutsch.
- Website: Seite `/leitweg-id.html` mit Prüfer für die Leitweg-ID (Aufbau, Länderkennzahl,
  Prüfziffer nach ISO/IEC 7064 MOD 97-10; berechnet fehlende oder falsche Prüfziffern) und
  Erklärung nach der Format-Spezifikation 2.0.2 der KoSIT: Aufbau, Berechnung, Feld BT-10, Peppol
  (Schema 0204), Herkunft, B2B. Alles im Browser. Verlinkt von Fußzeile, Startseite, Viewer und
  BR-DE-15.
- Fehlercode-Seiten der Syntaxregeln (UBL-CR, UBL-SR, CII-SR …): XML-Beispiel der betroffenen
  Stelle, bei CII das zugehörige ZUGFeRD-Feld (Profil EXTENDED oder übergeordnetes Feld) und
  verwandte Regeln zum selben Element.
- XRechnung-Viewer: Abschnitte „XRechnung in PDF umwandeln“ und „Auf Mac, Windows, Linux und
  Handy“ mit passenden Fragen und Antworten; Titel und Beschreibung geschärft.
- XRechnung-Viewer und App: Schalter „Expertenansicht“. Zeigt neben der Rechnung das Quell-XML
  (bei ZUGFeRD die eingebettete XML) mit Zeilennummern und Syntaxhervorhebung, lange
  Base64-Anhänge eingeklappt; im Viewer auf voller Fensterbreite, mobil untereinander. Feld und XML sind beidseitig verknüpft:
  Darüberfahren oder Fokussieren eines Feldes markiert sein Element und nennt BT-Nummer, deutschen
  Namen, Zeile und Pfad; ein Klick auf eine XML-Zeile (oder Pfeiltasten und Eingabetaste) markiert
  das Feld. Fehler und Warnungen der Prüfung stehen an ihrer XML-Zeile und, wo zuordenbar, am Feld,
  mit Link auf die Fehlercode-Seite. Das Skript (`assets/experten.js`) wird nur bei eingeschaltetem
  Schalter geladen; die Wahl steht im Local Storage (`rp-expertenansicht`, Datenschutzerklärung
  ergänzt). Dafür schreibt `internal/invoice` die Herkunft jedes Feldes mit (`ReadDocument`,
  `ReadExpert`), `xmltree.Document.Resolve` löst Schematron-Fundorte auf Elemente auf, und das
  WebAssembly-Programm liefert mit der Option `expert=true` Quell-XML, Herkunft und Fehlerorte.
- Website: Seite `/xrechnung-xml-vergleichen.html` (XRechnung-XML lesen, Feld BT-… finden, Fehler
  in der XRechnung finden) mit Pfadtabelle für UBL und CII und FAQ; in Sitemap und `llms.txt`.
- Website: Vergleichsseite `/kosit-validator.html` (KoSIT-Validator online und ohne Java):
  Unterschiede in einer Tabelle, wie die Übereinstimmung geprüft wird, wo es Abweichungen gibt und
  wann der KoSIT-Validator die bessere Wahl ist; mit FAQ.
- Website: XRechnung-Viewer (`/xrechnung-viewer.html`) für Nicht-Techniker. Zeigt XRechnung und
  ZUGFeRD/Factur-X als gewohnte Rechnung an (Absender, Empfänger, Positionen, Nachlässe, USt. je
  Satz, Zahlbetrag, Bankverbindung, Hinweise), mit Drucken/als PDF speichern, Anhängen zum
  Herunterladen und bei PDFs der eingebetteten XML. Nebenbei wird die Rechnung geprüft; Fehler
  erscheinen mit den deutschen Titeln der Fehlercode-Seiten (`fehlercodes/titel.json`). Alles im
  Browser, ohne Upload. Dafür liest `internal/invoice` (`Read`) die Rechnungsdaten aus UBL und CII.
- App (PWA): nach dem Öffnen einer Rechnung die Reiter „Rechnung“ (Ansicht wie im XRechnung-Viewer,
  drucken, eingebettete XML herunterladen) und „Prüfbericht“. Mit „Öffnen mit“ geöffnete Dateien
  starten bei „Rechnung“. Viewer und Ansicht sind offline verfügbar.
- Website: eine Seite je Fehlercode unter `/fehlercodes/` (z. B. `/fehlercodes/BR-DE-15.html`),
  erzeugt von `tools/genfehlercodes` aus den eingebauten Regelwerken: was die Regel bedeutet, wie
  man den Fehler behebt, betroffene Rechnungsfelder, Stufe je Prüfszenario (inklusive
  `customLevel` der KoSIT) sowie Kontext und XPath-Test aus dem Schematron. Für alle Regeln von
  KoSIT, PEPPOL, EN 16931 (BR, BR-CO, BR-CL) und die Syntaxregeln gibt es deutsche Erklärungen
  (handgeschrieben in `site/src/fehlercodes/*.md` oder aus Vorlagen für USt-Kategorien,
  Nachkommastellen und UBL/CII-Syntaxregeln). Dazu eine Übersicht mit Suche und eine eigene Sitemap
  `sitemap-fehlercodes.xml`; `sitemap.xml` ist jetzt ein Sitemap-Index auf sie und auf
  `sitemap-seiten.xml` mit den übrigen Seiten. Im Prüfbericht auf der Website führen die Codes direkt zu ihrer Seite.
- Website: Seite „Fehler melden“. Sie stellt eine Meldung zusammen (Art des Problems,
  Beschreibung, änderbare technische Angaben), die Besucher selbst als GitHub-Issue, per E-Mail
  oder über die Zwischenablage abschicken; die Seite sendet und speichert nichts. Die Prüfseite
  verlinkt sie bei unerwarteten Fehlern und unter jedem Ergebnis; die Fehlermeldung wird im
  Adressfragment übergeben, das nicht an den Server geht. Datenschutzerklärung um Abschnitt 7
  ergänzt.

### Geändert

- Website: Das Prüfprogramm (WebAssembly, ca. 5 MB) wird erst mit der ersten Datei geladen statt
  schon beim Aufruf der Seite; wer nur liest, lädt es nicht herunter. Die App lädt es weiterhin
  beim Start.

### Behoben

- Fehlercode-Seiten BR-DE-15, BR-63 und PEPPOL-EN16931-R010: Die Beispiel-Leitweg-ID
  `04011000-12345-67` hatte eine falsche Prüfziffer; jetzt `04011000-12345-03`.
- Website: Im Dunkelmodus war der Prüfbericht in allen Varianten unlesbar (weiße Schrift auf
  weißem Grund). Die HTML-Berichte zeichnen jetzt ihren eigenen Hintergrund und haben im
  Dunkelmodus hellere Rot-, Gelb- und Blautöne; der Bericht der KoSIT-Report-XSL, der nur für
  hellen Grund gestaltet ist, bleibt immer hell.
- Website: Die Kopfzeile von Impressum, Datenschutz und 404-Seite war auf Handys zu breit (Name
  abgeschnitten, Knopf „Rechnung prüfen“ ragte heraus), die der Startseite bei 320 px; jetzt
  passt sie ab 320 px Breite.

## [1.0.1] - 2026-12-04

### Behoben

- Einzeilige (minifizierte) XML-Rechnungen wurden quadratisch langsam geparst: 640 KB dauerten
  rund 2 Minuten und konnten den Dienst blockieren; jetzt unter einer Sekunde.
- Beträge mit sehr vielen Nullen am Ende (z. B. `1.` gefolgt von 100 000 Nullen) machten die
  Schematron-Prüfung quadratisch langsam.
- XML-Rechnungen in UTF-16 (mit Byte Order Mark) wurden als „weder PDF noch XML“ abgelehnt.
- XML-Rechnungen, die in den ersten 1024 Bytes `%PDF-` enthalten (etwa in einem Kommentar),
  wurden als PDF gelesen und abgelehnt.
- Ein defekter oder zu großer zusätzlicher `.xml`-Anhang in einer PDF verhinderte die Prüfung der
  eingebetteten Rechnung.
- `check` brach bei einer nicht lesbaren Datei ab, ohne die übrigen Dateien zu prüfen und ohne
  JUnit-Bericht; jetzt wird sie als Fehler gemeldet (Exit-Code 2) und es geht weiter.
- Website: Wurden zwei Dateien kurz nacheinander geprüft, konnte das Ergebnis der älteren das der
  neueren überschreiben.
- WebAssembly: Speicherleck pro Prüfung im Browser.

### Sicherheit

- PDF-Anhänge: höchstens 16 `.xml`-Anhänge und 100 MB werden dekodiert, nur einer gleichzeitig im
  Speicher. Vorher konnte eine 20-MB-PDF mit vielen stark komprimierten Anhängen Gigabytes
  belegen.

### Hinzugefügt

- Fertige Binaries im GitHub-Release für Linux, macOS und Windows (amd64, arm64), mit
  `SHA256SUMS` und einer `.sha256`-Datei je Binary.
- Dieses Changelog; die Release-Notes werden daraus erzeugt.

## [1.0.0] - 2026-12-04

### Hinzugefügt

- Prüfung von E-Rechnungen wie der KoSIT-Validator, in reinem Go: ZUGFeRD 2.5.2 / Factur-X
  1.09.2 (alle Profile), XRechnung 3.0.2 und EN 16931, UBL und CII, als XML oder PDF mit
  eingebetteter XML.
- Eigener XML-Parser, XSD-Validator, XPath-2.0- und XSLT-2.0-Prozessor; Prüfbericht (VARL samt
  HTML) identisch mit KoSIT 1.6.3 auf 219 Testrechnungen.
- CLI (`check`, `extract`, `healthcheck`, `version`) mit Ausgabe als Text, JSON, JSON Lines,
  VARL-XML, HTML und JUnit; Berichtsvarianten full, short, clerk (deutsch, nach Rechnungsfeld)
  und kosit.
- HTTP-Dienst mit `/api/v1/validate` und der Legacy-API `/validator`.
- Container-Image für linux/amd64 und linux/arm64, Helm-Chart (OCI) und Docker-Compose-Beispiel.
- Website rechnungsprüfer.eu: Prüfung im Browser (WebAssembly, ohne Upload), installierbar als App.

[Unveröffentlicht]: https://github.com/ExtremTechniker/einvoice-validator/compare/v1.2.0...HEAD
[1.2.0]: https://github.com/ExtremTechniker/einvoice-validator/compare/v1.1.1...v1.2.0
[1.1.1]: https://github.com/ExtremTechniker/einvoice-validator/compare/v1.1.0...v1.1.1
[1.1.0]: https://github.com/ExtremTechniker/einvoice-validator/compare/v1.0.1...v1.1.0
[1.0.1]: https://github.com/ExtremTechniker/einvoice-validator/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/ExtremTechniker/einvoice-validator/releases/tag/v1.0.0
