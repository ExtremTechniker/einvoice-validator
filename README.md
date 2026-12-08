# einvoice-validator

Prüft elektronische Rechnungen nach den derzeit gültigen deutschen und europäischen Standards —
mit den **offiziellen Regelwerken** und **demselben Ergebnis wie der
[KoSIT-Validator](https://github.com/itplr-kosit/validator)**, aber **in reinem Go, ohne Java**:

| Format | Syntax | Regelwerk |
|---|---|---|
| ZUGFeRD 2.5.2 / Factur-X 1.09.2: MINIMUM, BASIC WL, BASIC, EN 16931 (Comfort), EXTENDED | CII | FeRD (XML Schema + Schematron) |
| XRechnung 3.0.2 (CIUS, Extension, CVD) | UBL Invoice, UBL CreditNote, CII | KoSIT + CEN EN 16931 |
| reines EN 16931 | UBL Invoice, UBL CreditNote (CII: siehe ZUGFeRD EN 16931) | CEN EN 16931 |

- nimmt **PDF** (eingebettete `factur-x.xml` / `zugferd-invoice.xml` / `xrechnung.xml`) **oder XML** an
- **identisch mit KoSIT 1.6.3**: auf 219 Rechnungen — alle XML-Beispiele des FeRD-Release, die
  KoSIT-XRechnung-Testsuite, die Testfälle der KoSIT-Konfiguration und Schemafehler-Varianten —
  ist der *ganze* Prüfbericht (VARL samt HTML) gleich (siehe *Entwicklung*)
- Berichte für Technik (JSON, VARL, CI) und für die **Sachbearbeitung** (deutsch, nach Rechnungsfeld)
- ein statisches Binary, Regelwerke eingebettet; Start ~1 s, ~5–100 ms pro Rechnung
- `POST /validator` ist kompatibel zur API des früheren `xrechnung-validator` (siehe *Legacy-API*)
- läuft auch **im Browser** (WebAssembly, ohne Upload): **https://rechnungsprüfer.eu**

## Wie es funktioniert

Der Ablauf entspricht KoSITs `DefaultCheck`:

1. **XML parsen** (`internal/xmltree`): DOCTYPE/Entities in Rechnungen werden abgelehnt (wie
   KoSITs gehärteter Parser).
2. **Szenario wählen** (`internal/engine`): genau ein `<match>`-Ausdruck aus `scenarios.xml` muss
   passen. Mehrere Konfigurationen werden in Reihenfolge geladen; passt eine Rechnung auf
   Szenarien mehrerer Konfigurationen, gilt die erste (siehe *Regelwerke*).
3. **XML Schema** (`internal/xsd`): eigener XSD-Validator (Element- und Attributreferenzen,
   Wildcards, `complexContent`/`simpleContent`-Ableitungen, alle gängigen eingebauten Typen),
   Fehlermeldungen und Positionen wie Xerces (`cvc-complex-type.2.4.a` …), Abbruch nach 50 Fehlern.
4. **Schematron** (nur wenn schemavalide): die *kompilierten* Schematron-XSLTs der Konfiguration.
   ISO-Skeleton-Kompilate (FeRD) laufen auf einem schnellen eigenen Interpreter
   (`internal/schematron`), alle anderen (SchXslt: CEN, KoSIT) wie bei KoSIT auf dem eigenen
   **XSLT-2.0-Prozessor** (`internal/xslt`), dessen SVRL-Ausgabe ausgewertet wird. Darunter liegt
   eine eigene **XPath-2.0-Engine** (`internal/xpath`) mit `xs:decimal`-Arithmetik wie Saxon.
5. **Prüfbericht und Bewertung** wie bei KoSIT: Die Ergebnisse aller Schritte gehen als
   `createReportInput` in die Report-XSL des Szenarios (`createReport`, ohne Szenario
   `noScenarioReport`), die den VARL-Bericht samt HTML erzeugt; `acceptMatch` darauf ist die
   Empfehlung (`accepted`), inklusive `customLevel` der Konfiguration. Eigene Report-XSLs
   (z. B. Customization Layer von `default-report.xsl`) gehen mit `-report-xsl` / `REPORT_XSL`.
6. **Felder**: Jede Schematron-Meldung bekommt das betroffene Rechnungsfeld (BT/BG-Nummer und
   Name), die Rechnungsposition (BT-126) und die im Regeltext genannten BTs — Grundlage des
   Sachbearbeiter-Berichts.

Stößt der Loader auf ein XSD-, XSLT- oder XPath-Konstrukt, das nicht implementiert ist, schlägt
der **Start** fehl — es wird nie stillschweigend weniger geprüft.

## API

| Endpoint | Beschreibung |
|---|---|
| `POST /api/v1/validate` | Body = PDF/XML (roh oder multipart Feld `file`). Parameter siehe *Berichte* |
| `POST /validator` | Legacy: `{filename, command_line, exit_code, output, result}` — `exit_code` 0 = akzeptiert, 1 = abgelehnt, 2 = kein lesbares PDF/XML |
| `GET /` | Upload-Formular |
| `GET /healthz` | Liveness (Prozess läuft) |
| `GET /readyz` | Readiness |

```sh
curl --data-binary @rechnung.pdf http://localhost:6081/api/v1/validate
```

```json
{
  "source": {"type": "xml", "syntax": "UBL-Invoice",
             "guideline": "urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0", "profile": "XRECHNUNG"},
  "accepted": false,
  "valid": false,
  "scenario_matched": true,
  "scenario": "EN16931 XRechnung (UBL Invoice)",
  "document": {"seller": "…", "id": "…", "issue_date": "2026-12-03"},
  "steps": [{"id": "val-xsd", "valid": true}, {"id": "val-sch.1", "valid": true}, {"id": "val-sch.2", "valid": false}],
  "messages": [{"step": "val-sch.2", "level": "error", "code": "BR-DE-15", "text": "…", "location": "/Q{…}Invoice[1]",
                "terms": [{"id": "BT-10", "name": "Buyer reference"}]}],
  "errors": 1, "warnings": 0, "infos": 0,
  "duration_ms": 12
}
```

`accepted` ist die Empfehlung des Szenarios (KoSIT `acceptMatch`) und der Wert, nach dem man
handeln sollte. `valid` wird schon bei Warnungen `false`. `level` berücksichtigt die
`customLevel` der Konfiguration (KoSIT: „Adj. Grad“). Kann eine Regel nicht ausgewertet werden
(bei KoSIT ein Verarbeitungsfehler), steht der Fehler in `processing_error` und `accepted` ist
`false`.

Status: 200 = Validierung gelaufen (Ergebnis in `accepted`), 422 = weder PDF mit Rechnungs-XML
noch XML, 413 = zu groß. `/validator` antwortet wie früher auch bei unlesbaren Dokumenten mit
200 und `exit_code` 2.

## Berichte

Format und Inhalt sind getrennt wählbar — CLI-Flags bzw. gleichnamige API-Parameter:

| CLI | API | |
|---|---|---|
| `-f text\|json\|jsonl\|xml\|html\|junit` | `format=` | `jsonl` eine Zeile je Datei, `junit` ein Testfall je Datei (CI); `xml` ist immer der vollständige VARL-Bericht der Report-XSL |
| `-report full` | `report=full` | alles: alle Stufen, Fundstellen (XPath/Zeile), Prüfschritte (Standard) |
| `-report short` | `report=short` | Urteil, Profil, Rechnungsnummer/-datum/Verkäufer, nur Fehler, ohne Fundstellen |
| `-report clerk` | `report=clerk` | für Sachbearbeitung, deutsch: Urteil mit Handlungsempfehlung, Meldungen nach Rechnungsfeld und Position statt XPath |
| `-report kosit` | `report=kosit` | mit `html`: der HTML-Bericht der Report-XSL (KoSIT-Layout, inkl. Rechnungsinhalt) |
| `-min-level warning` | `min_level=` | nur Meldungen ab dieser Stufe |
| `-no-location` | `location=false` | ohne XPath/Zeilennummern |
| `-max-messages 20` | `max_messages=` | höchstens N Meldungen (Rest gezählt in `omitted_messages`) |
| `-report-xsl datei.xsl` | (`REPORT_XSL`) | andere KoSIT-Report-XSL statt der der Konfiguration |

Filter ändern nie das Urteil und die Zähler (`errors`, `warnings`), nur was angezeigt wird.

## Betrieb

```sh
docker compose up --build      # aus dem Quellcode, http://localhost:6081

einvoice-validator check rechnung.pdf             # Textbericht, Exit 0/1/2
einvoice-validator check eingang/                 # alle .xml/.pdf im Ordner
einvoice-validator check -report clerk -f html rechnung.pdf > bericht.html
einvoice-validator check -f junit eingang/*.xml > junit.xml   # CI
einvoice-validator extract rechnung.pdf > rechnung.xml   # eingebettetes XML, Profil auf stderr
einvoice-validator version
einvoice-validator healthcheck   # Exit 0, wenn der Dienst auf $LISTEN bereit ist (Container-Healthcheck)
```

### Konfiguration

Umgebungsvariablen (`RULES_DIR`, `RULES_SCENARIOS` und `REPORT_XSL` gelten auch für `check`):

| Variable | Default | |
|---|---|---|
| `LISTEN` | `:8080` | Adresse des Dienstes |
| `RULES_DIR` | – | statt der eingebetteten Regelwerke: KoSIT-Konfigurationsordner, mit `:` getrennt, der erste hat Vorrang |
| `RULES_SCENARIOS` | `scenarios.xml` | Szenariodatei relativ zu jedem `RULES_DIR` |
| `REPORT_XSL` | – | KoSIT-Report-XSL statt der der Konfiguration |
| `MAX_BODY_MB` | `20` | größte angenommene Datei, darüber 413 |
| `LOG_FORMAT` | `json` | oder `text` |

### Binaries

Zu jedem Release liegen fertige Binaries unter
[Releases](https://github.com/ExtremTechniker/einvoice-validator/releases): Linux, macOS und
Windows, jeweils amd64 und arm64, mit `SHA256SUMS` und einer `.sha256`-Datei je Binary. Ein
Binary, Regelwerke eingebettet, keine weiteren Abhängigkeiten. Änderungen: [CHANGELOG.md](CHANGELOG.md).

```sh
curl -LO https://github.com/ExtremTechniker/einvoice-validator/releases/latest/download/einvoice-validator-linux-amd64
curl -LO https://github.com/ExtremTechniker/einvoice-validator/releases/latest/download/einvoice-validator-linux-amd64.sha256
sha256sum -c einvoice-validator-linux-amd64.sha256
chmod +x einvoice-validator-linux-amd64
./einvoice-validator-linux-amd64 check -report clerk rechnung.pdf
```

### Docker

Das Image (`ghcr.io/extremtechniker/einvoice-validator`, linux/amd64 und linux/arm64) hat das
Binary als Entrypoint; die Argumente wählen den Modus — ohne Argumente läuft der Dienst:

```sh
# Dienst (Standard, Befehl serve)
docker run --rm -p 8080:8080 ghcr.io/extremtechniker/einvoice-validator

# CLI: Dateien per Volume hineingeben, Exit-Code 0/1/2 wie lokal
docker run --rm -v "$PWD:/data:ro" ghcr.io/extremtechniker/einvoice-validator \
  check -report clerk /data/rechnung.pdf
docker run --rm -v "$PWD/eingang:/data:ro" ghcr.io/extremtechniker/einvoice-validator \
  check -f junit /data > junit.xml   # Ordner: alle .xml/.pdf darin (im Container expandiert kein Glob)
```

Der Dienst lauscht im Container auf **8080**, braucht kein Volume und kommt mit ~150 MiB
Speicher aus. Das Image ist distroless (keine Shell, kein curl) und läuft als UID 65532;
eingebundene Dateien müssen für alle lesbar sein. Für Healthchecks prüft sich das Binary selbst:
`/einvoice-validator healthcheck`.

### Docker Compose

[`examples/docker-compose/compose.yml`](examples/docker-compose/compose.yml): der Dienst aus dem
fertigen Image mit Healthcheck, schreibgeschützt, ohne Capabilities und mit Speicherlimit; dazu
ein Dienst `check` für die CLI auf einen Eingangsordner.

```sh
cd examples/docker-compose
docker compose up -d                 # http://localhost:8080
docker compose run --rm check        # prüft alle .xml/.pdf in ./eingang, Exit 0/1/2
```

### Kubernetes (Helm)

Das Chart [`charts/einvoice-validator`](charts/einvoice-validator) liegt zu jedem Release als
OCI-Artefakt in GHCR, mit derselben Version wie das Image:

```sh
helm install einvoice-validator oci://ghcr.io/extremtechniker/charts/einvoice-validator --version X.Y.Z
```

Deployment mit Startup-/Readiness-/Liveness-Probes, PodDisruptionBudget, optional Ingress oder
Gateway-API-HTTPRoute, HPA und eigenen KoSIT-Konfigurationen als Volumes; restriktiver
Security-Context. Werte: [Chart-README](charts/einvoice-validator/README.md).

### CI

`.github/workflows/ci.yml`: gofmt, `go vet` und `go test -race`; danach wird das amd64-Image
gebaut und im CLI- und Dienst-Modus geprüft, dann für linux/amd64 und linux/arm64 gebaut
(Cross-Compiling ohne Emulation) und — außer bei Pull Requests — nach GHCR gepusht: `main` →
`main`, `latest`, `sha-…`; Tag `v1.2.3` → `1.2.3`, `1.2`. Die Version steht im Binary
(`einvoice-validator version`) und im Log beim Start. Das Helm-Chart wird bei jedem Lauf mit
`helm lint --strict` und kubeconform geprüft (Standardwerte und `ci/*-values.yaml`) und bei
einem Tag `v1.2.3` als Version `1.2.3` nach `oci://ghcr.io/extremtechniker/charts` gepusht. Zum
Tag erstellt der Job `release` außerdem das GitHub-Release mit den Binaries für Linux, macOS und
Windows (amd64, arm64), `SHA256SUMS` und `.sha256` je Binary; die Release-Notes sind der Abschnitt
der Version aus [CHANGELOG.md](CHANGELOG.md) (`tools/release-notes.sh`). Fehlt er, scheitert
schon der Test-Job des Tags, bevor Image und Chart veröffentlicht werden.

## Regelwerke

Eingebettet (`rules/`), jeweils unverändert aus den offiziellen Quellen; Herkunft, Prüfsummen,
Lizenzen und Update-Anleitung in der `SOURCE.md` des Ordners:

- `rules/zugferd-2.5.2/`: FeRD-Schemata und -Schematron (`ferd/`), KoSIT-Report-XSLs (`kosit/`),
  eigene `scenarios.xml` (ein Szenario je Profil, genau die Kennungen aus den FeRD-Codelisten),
  `paths/` (Hüllen für lesbare Fundstellen), `fields.tsv` (Feldnamen aus den FeRD-`.xlsx`,
  erzeugt mit `go run ./tools/genfields`).
- `rules/xrechnung-3.0.2/`: die KoSIT-Prüfkonfiguration für XRechnung 3.0.2 (Release
  v2026-08-31) mit UBL-2.1- und CII-D16B-Schemas, CEN-Schematron 1.3.16 und
  XRechnung-Schematron 2.6.0.

**Vorrang:** Die ZUGFeRD-Konfiguration wird zuerst geladen. Eine reine EN-16931-Rechnung in CII
(`urn:cen.eu:en16931:2017`) passt auf beide; sie wird als ZUGFeRD EN 16931 (Comfort) mit den
FeRD-Regeln geprüft. (KoSIT selbst lehnt bei zwei passenden Szenarien ab; mit jeweils einer
Konfiguration ist das Ergebnis identisch mit KoSIT.)

Beide `scenarios.xml` laufen auch im KoSIT-Validator (`java -jar validator.jar -s scenarios.xml -r .`).

## Grenzen

- Nicht enthalten: Peppol BIS Billing (OpenPeppol veröffentlicht die Regeln ohne Lizenz, sie
  dürfen nicht mitgeliefert werden; als eigene Konfiguration über `RULES_DIR` ladbar, wenn sie
  als kompiliertes Schematron vorliegen) und das veraltete ZUGFeRD 1.0.
- XSLT: der Umfang, den KoSIT-Report-XSLs und kompiliertes Schematron (ISO-Skeleton, SchXslt)
  nutzen; kein `xsl:sort`, `for-each-group`, `analyze-string`, `result-document`, `key`,
  `apply-imports`, Tunnelparameter.
- XSD: kein `xs:group`, `substitutionGroup`, `list`/`union`, `xsi:type`, Identity Constraints.
- XPath 2.0 ohne Schema-Typisierung (`treat as` nicht unterstützt, `instance of` ohne
  Typannotationen; `xs:dateTime` nur als Text).
- Sachbearbeiter-Bericht: Feldnamen auf Englisch (die FeRD-Tabellen haben nur EN/FR);
  Regeltexte unverändert aus den Regelwerken. Für UBL gibt es keine frei lizenzierte Tabelle
  Feld→Pfad; dort werden die Felder genannt, die der Regeltext nennt.
- Rechenregeln: geprüft wird, was die Standards vorgeben (Summen, Steuerbeträge, BR-CO-…).
  „Positionsbetrag = Menge × Preis“ gehört nicht dazu.
- PDF/A-Konformität und XMP-Metadaten werden nicht geprüft (wie bei KoSIT); geprüft wird das
  eingebettete XML.

## Legacy-API

`POST /validator` antwortet im Format des früheren PHP-Dienstes `xrechnung-validator`
(`{filename, command_line, exit_code, output, result}`), damit bestehende Clients weiterlaufen.
`exit_code`: 0 = akzeptiert, 1 = abgelehnt, 2 = kein lesbares PDF/XML (dann trotzdem Status 200).

## Lizenz

Apache License 2.0 (`LICENSE`). Die mitgelieferten Regelwerke stehen unter ihren eigenen
Lizenzen (Apache 2.0, EUPL 1.2 für die CEN-Regeln, OASIS- bzw. UN/CEFACT-Bedingungen für die
UBL- und CII-Schemas) — Übersicht in `NOTICE`, Details in den `SOURCE.md` der Regelordner.
Bibliotheken: `THIRD_PARTY_LICENSES` (nach Abhängigkeits-Updates neu erzeugen:
`sh tools/third-party-licenses.sh`).

FeRD verlangt einen sichtbaren Hinweis, dass die Anwendung auf dem ZUGFeRD-Standard beruht und
die Wiedergabe mit Erlaubnis von CEN und DIN erfolgt; er steht in Weboberfläche, HTML-Berichten
und `--help`. Dieses Projekt steht in keiner Verbindung zu AWV/FeRD, KoSIT, CEN oder OASIS;
„ZUGFeRD“ und „FeRD“ sind Marken der AWV e.V.

## Entwicklung

```sh
go test -race ./...
```

Kein Java nötig. Die Tests decken XPath-Semantik und XSLT-Muster, XSD-Fälle, das Laden aller
Regelwerke, Feldzuordnung, Report-Varianten, beide Konfigurationen zusammen, End-to-End-Fälle
und die HTTP-API (inkl. im Test erzeugter PDFs) ab. `testdata/kosit/` enthält Prüfberichte, die
KoSIT 1.6.3 erzeugt hat; Engine und XSLT-Prozessor müssen sie genau reproduzieren.

Abgleich mit dem echten KoSIT-Validator über beliebig viele Rechnungen. KoSIT läuft einmal je
eingebetteter Konfiguration; verglichen wird der ganze VARL-Bericht inkl. HTML (nur Engine-Name
und Zeit ausgenommen):

```sh
KOSIT_JAR=…/validator-1.6.3-standalone.jar \
EXAMPLES=…/ZUGFeRD_2.5.2_DE/Beispiele:…/xrechnung-testsuite/instances \
  go test ./internal/engine -run KoSIT -v
```

Stand 2026-12-04: 219 von 219 Rechnungen identisch (61 FeRD-Beispiele, 86 aus der
XRechnung-Testsuite 2026-08-31, 57 Testfälle der KoSIT-Konfiguration, 15 Schemafehler-Varianten).

## Website

`site/` ist die Website https://rechnungsprüfer.eu (GitHub Pages): statische Seiten auf Deutsch
und Englisch, Tailwind CSS
(lokal gebaut, keine CDNs) und der Validator als WebAssembly (`cmd/wasm`), der die Rechnung im
Browser prüft. Sie ist als App installierbar (PWA: startet `app.html` mit nur dem Validator, offline nutzbar, „Öffnen mit“ für PDF/XML; der
Service Worker wird nur in der installierten App registriert). Gebaut und veröffentlicht wird sie
von `.github/workflows/pages.yml`.

Lokal (braucht Go, Node und Python 3):

```sh
cd site
npm ci              # einmal: Tailwind CLI installieren
npm run dev         # bauen und Dev-Server starten: http://localhost:8000
```

| Befehl (in `site/`) | |
|---|---|
| `npm run dev` | `build.sh` und danach `npm run serve` |
| `npm run build` | nur bauen (`./build.sh` → `site/dist`) |
| `npm run serve` | nur `site/dist` ausliefern; anderer Port: `PORT=9000 npm run serve` |

Der Server läuft weiter, wenn man in einem zweiten Terminal neu baut (`npm run build`): `build.sh`
leert `dist/`, statt es zu ersetzen. Danach die Seite neu laden. Der Service Worker (Cache) ist nur in
der installierten App aktiv; im Browser-Tab kommt nach dem Neuladen immer der neue Stand.

Unter `/fehlercodes/` hat jeder Fehlercode der eingebauten Regelwerke eine eigene Seite (Bedeutung,
Lösung, betroffene Felder, Stufe je Szenario, Schematron-Test) und eine eigene Sitemap
(`sitemap-fehlercodes.xml`; `sitemap.xml` ist ein Index auf sie und `sitemap-seiten.xml`). `build.sh` erzeugt sie mit
`go run ./tools/genfehlercodes` aus `rules/` und den Texten in `site/src/fehlercodes/`: dort
stehen die Seitenvorlagen (`templates.html`) und die handgeschriebenen Erklärungen (`*.md`, ein
Abschnitt `# CODE` je Regel: Titel, Erklärung, `---`, Lösung). Regeln ohne eigenen Text bekommen
ihn aus Vorlagen in `tools/genfehlercodes/families.go`. Ein Text für einen Code, den es in den
Regelwerken nicht gibt, bricht den Build ab.

`xrechnung-viewer.html` zeigt eine Rechnung lesbar an: Die WebAssembly liefert neben dem
Prüfergebnis die Rechnungsdaten (`invoice.Read`, UBL und CII), `assets/viewer.js` stellt sie dar.

`og.png` entsteht aus `site/src/og.html` (Befehl steht in der Datei).

### Sprachen und Texte (i18n)

Die Seiten gibt es in mehreren Sprachen: Deutsch ist die Standardsprache unter `/`, jede
weitere Sprache liegt in einem Unterverzeichnis (`/en/`, `/en/impressum.html` …). `build.sh`
erzeugt sie mit `tools/gensite` aus Vorlagen und Übersetzungsdateien:

| Pfad | Inhalt |
| --- | --- |
| `site/i18n/config.json` | Sprachen (Code, Name, `bcp47`, `og_locale`, `published`), Seiten, Basis-URL |
| `site/i18n/<sprache>.json` | Texte als `"schlüssel": "Text"`; HTML ist erlaubt, Links mit ``{{url `/impressum.html`}}`` |
| `site/i18n/<sprache>/NAME.html` | lange Texte (Schlüssel `NAME`), z. B. `impressum.body.html` |
| `site/pages/*` | Vorlagen (Go `text/template`), `_partials.html` mit Kopfzeile, Fußzeile, Sprachumschalter, Prüfoberfläche |
| `site/static/` | Dateien ohne Text, unverändert kopiert (Skripte, Bilder, `llms.txt`, `robots.txt`) |

In den Vorlagen: `{{t "schlüssel"}}` (Text der Seitensprache, HTML ungeprüft), `{{attr "schlüssel"}}`
(derselbe Text maskiert, für Attributwerte wie `content="…"`, `aria-label="…"`), `{{url "/pfad"}}` (Pfad in der
Seitensprache), `{{abs "/"}}` (absolute Adresse), `{{hreflang}}` (Alternativ-Links),
`{{robots "index, follow"}}`, `{{.BaseURL}}{{.Canonical}}` (canonical), `{{json …}}` (für JSON-LD, Manifest und Skripte), `{{langOf "schlüssel"}}`
(` lang="de-DE"`, wenn der Text fehlt und Deutsch einspringt). Texte für JavaScript haben den
Präfix `js.`; der Build schreibt sie nach `assets/i18n/<sprache>.js`, die Skripte holen sie mit
`I18N.t("schlüssel", { name: … })` und Pfade mit `I18N.url("/pfad")`.

- **Text ergänzen oder ändern:** Schlüssel in `site/i18n/de.json` anlegen (Deutsch muss jeden
  Schlüssel haben, sonst bricht der Build ab), in der Vorlage bzw. im Skript verwenden und in den
  anderen Sprachdateien übersetzen. Fehlt eine Übersetzung, steht dort der deutsche Text; der
  Build meldet, wie viele fehlen (`go run ./tools/gensite -v` listet sie, `-strict` macht daraus
  einen Fehler).
- **Sprache ergänzen:** Eintrag in `languages` in `config.json` mit `"published": false`, dazu
  `site/i18n/<code>.json` (anfangs `{}`). Die Seiten werden dann unter `/<code>/` gebaut, sind
  aber `noindex` und weder im Sprachumschalter noch in hreflang oder der Sitemap. Ist die
  Übersetzung fertig, `"published": true` setzen. Vorbereitet sind `es`, `it` und `fr`.
- **Seite ergänzen:** Vorlage in `site/pages/`, Eintrag in `pages` in `config.json`
  (`sitemap: true` für die Sitemap, `languages` um sie auf einzelne Sprachen zu beschränken, wie
  bei `404.html` und `sw.js`; `main` mit dem Schlüssel des Hauptinhalts: fehlt er in einer
  Sprache, gilt die Seite dort als nicht übersetzt – `noindex`, canonical auf die deutsche
  Fassung, nicht in hreflang und Sitemap; `offline: true` hält sie in der installierten App
  offline vor; `error: true` für die 404-Seite, deren Sprachumschalter auf die Startseiten führt).

Die Sitemap `sitemap.xml` ist ein Index aller `sitemap-*.xml` in `dist/` (am Ende von `build.sh`
mit `gensite -sitemap-index` geschrieben); `gensite` schreibt
`sitemap-seiten.xml` mit hreflang-Angaben. Weitere Generatoren (etwa für die Fehlercode-Seiten)
legen ihre eigene `sitemap-*.xml` ab und erscheinen damit automatisch im Index.

Noch nicht übersetzt sind der Prüfbericht selbst (HTML aus `internal/report`, immer Deutsch) und
die statischen Seiten in `site/static/` (XRechnung-Viewer, Leitweg-ID, KoSIT-Vergleich). Die
Rechnungsansicht (`assets/invoice-view.js`) holt ihre Texte aus `js.iv.*`; ohne `I18N` (im
deutschen Viewer) nimmt sie die deutschen Texte aus dem Skript.
