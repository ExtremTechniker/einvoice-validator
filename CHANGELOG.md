# Changelog

Alle nennenswerten Änderungen. Format nach [Keep a Changelog](https://keepachangelog.com/de/1.1.0/),
Versionen nach [Semantic Versioning](https://semver.org/lang/de/).

Für ein Release: die Einträge unter *Unveröffentlicht* in einen Abschnitt `## [X.Y.Z] - JJJJ-MM-TT`
verschieben, Link unten ergänzen, committen und dann `vX.Y.Z` taggen. Der Release-Job in
`.github/workflows/ci.yml` nimmt diesen Abschnitt als Release-Notes und bricht ab, wenn er fehlt.

## [Unveröffentlicht]

### Behoben

- Website: Im Dunkelmodus war der Prüfbericht in allen Varianten unlesbar (weiße Schrift auf
  weißem Grund). Die HTML-Berichte zeichnen jetzt ihren eigenen Hintergrund und haben im
  Dunkelmodus hellere Rot-, Gelb- und Blautöne; der Bericht der KoSIT-Report-XSL, der nur für
  hellen Grund gestaltet ist, bleibt immer hell.
- Website: Die Kopfzeile von Impressum, Datenschutz und 404-Seite war auf Handys zu breit (Name
  abgeschnitten, Knopf „Rechnung prüfen“ ragte heraus), die der Startseite bei 320 px; jetzt
  passt sie ab 320 px Breite.
  
### Hinzugefügt

- Website: mehrsprachig. Die Seiten entstehen beim Bauen (`tools/gensite`) aus Vorlagen
  (`site/pages/`) und Texten je Sprache (`site/i18n/`); Deutsch bleibt unter `/`, Englisch ist
  neu unter `/en/` (Startseite, App, Impressum, Fehler melden und Prüfoberfläche übersetzt; die
  Datenschutzerklärung – bis zur Übersetzung `noindex` mit canonical auf die deutsche Fassung –
  und der Prüfbericht selbst vorerst nur auf Deutsch). Sprachumschalter in
  Kopf- und Fußzeile, `hreflang`-Links, Sitemap je Sprache (`sitemap.xml` ist jetzt ein Index),
  App-Manifest je Sprache, Offline-Kopie der App in allen freigeschalteten Sprachen. Spanisch,
  Italienisch und Französisch sind als Entwurf angelegt (gebaut, aber `noindex` und nicht
  verlinkt). Wie man Texte und Sprachen ergänzt, steht in der README unter „Sprachen und Texte“.
- Website: Seite „Fehler melden“. Sie stellt eine Meldung zusammen (Art des Problems,
  Beschreibung, änderbare technische Angaben), die Besucher selbst als GitHub-Issue, per E-Mail
  oder über die Zwischenablage abschicken; die Seite sendet und speichert nichts. Die Prüfseite
  verlinkt sie bei unerwarteten Fehlern und unter jedem Ergebnis; die Fehlermeldung wird im
  Adressfragment übergeben, das nicht an den Server geht. Datenschutzerklärung um Abschnitt 7
  ergänzt.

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

[Unveröffentlicht]: https://github.com/ExtremTechniker/einvoice-validator/compare/v1.0.1...HEAD
[1.0.1]: https://github.com/ExtremTechniker/einvoice-validator/compare/v1.0.0...v1.0.1
[1.0.0]: https://github.com/ExtremTechniker/einvoice-validator/releases/tag/v1.0.0
