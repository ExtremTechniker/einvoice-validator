# Regelwerk ZUGFeRD 2.6.0 / Factur-X 1.10.0

| Ordner | Herkunft | Änderungen |
|---|---|---|
| `ferd/Schema/` | FeRD-Release `ZUGFeRD_2.6.0_DE.zip` von https://www.ferd-net.de/standards/zugferd (SHA-256 der ZIP: `9d0ef87845a3cf5b710bfb0cbb10406e7412d417e95c05bad3d15cbaf3b8fd9e`), Ordner `Schema/`; Apache-2.0 laut FeRD (`ferd/LICENSE`, Hinweise in `ferd/NOTICE`) | keine |
| `kosit/` | `src/default-report.xsl`, `src/xrechnung-report.xsl` aus https://github.com/itplr-kosit/validator-configuration-xrechnung, Release `v2026-08-31`, Apache-2.0 (`kosit/LICENSE` und `kosit/NOTICE` aus demselben Release) | keine |
| `paths/` | eigene Hüllen um die FeRD-Schematron-XSLTs: importieren sie unverändert und geben Fundstellen mit Präfixen aus (`/rsm:…[1]`) | – |
| `scenarios.xml` | eigene KoSIT-Szenariokonfiguration | – |
| `fields.tsv` | erzeugt mit `tools/genfields` aus den FeRD-Tabellen `Factur-X_1.10.0_*.xlsx` (BT/BG-ID, englischer Name, XPath) | – |

Aus `ferd/Schema/` übernommen sind je Profil nur die XSDs und `_XSLT_*/` (kompilierte
Schematron-XSLT samt Codelisten-DB `*_codedb.xml`). Nicht übernommen: `.sch`-Quellen,
`.xlsx`, `5. CII D25A-1 XSD` (vollständiges UN/CEFACT-Schema; geprüft wird gegen die Profil-XSDs).

## Lizenzen

- **FeRD** (https://www.ferd-net.de/ueber-uns/ressourcen-1/veroeffentlichungen/haftungsausschluss-und-nutzungsrechte,
  geprüft 2026-12-04): Für die technischen Artefakte (Schemata und Schematron) gilt Apache 2.0.
  Anwendungen auf Basis des Standards müssen sichtbar erklären, dass sie eine Anwendung der
  Veröffentlichung sind und die Wiedergabe mit Erlaubnis von CEN und DIN als Copyright-Inhaber
  erfolgt – steht in der Weboberfläche, in den HTML-Berichten und in `--help`.
  Spezifikationstexte, Beispiele und sonstige Daten dürfen nur mit Zustimmung der AWV e.V.
  vervielfältigt werden; deshalb liegen keine FeRD-Beispielrechnungen im Repository.
  Offen: `fields.tsv` stammt aus den `.xlsx`-Tabellen des Infopakets (nicht ausdrücklich
  „Schemata und Schematron“); die Feldnamen sind die EN-16931-Begriffe.
- **KoSIT** (`kosit/`): Apache 2.0, `kosit/LICENSE` und `kosit/NOTICE` unverändert aus dem Release.

## Gültigkeit und Änderungen gegenüber 2.5.2

Veröffentlicht 2026-12-08, laut FeRD gültig ab **2027-01-04**. Die Kennungen (BT-24) sind
unverändert, eine Rechnung sagt also nicht, nach welchem Release sie erstellt wurde; laut
Spezifikation (Kap. 6.6.2) prüft man immer mit dem aktuellen. Abwärtskompatibel bis auf wenige
Verschärfungen und Korrekturen im Schematron:

- BR-50, BR-61: bei Überweisung (Zahlungsart 30, 58) fällt jetzt auch eine ganz fehlende
  Kontogruppe auf, nicht nur eine leere.
- BR-CO-03: BT-7 und BT-8 schließen sich über die ganze Rechnung aus, nicht nur je
  Steueraufschlüsselung.
- Mengeneinheiten sind im Schema auf 3 Zeichen begrenzt, das Länderpräfix `AN` entfällt.
- Regeln für IGIC/IPSI heißen BR-IG-…/BR-IP-… statt BR-AF-…/BR-AG-…; BR-FXEXT-S08b heißt
  BR-FXEXT-S-08b; BR-FXEXT-27 (listID der Steuerart) ersetzt BR-FXEXT-04.
- Jede Regel hat jetzt eine Stufe (`fatal`/`warning`).
- EXTENDED neu: alter und neuer Preis (BT-X-617, BT-X-618), effektiver Nettopreis (BT-X-623),
  Beträge inklusive USt. (BT-X-619 bis BT-X-630), mehrere vorausgegangene Rechnungen je Position.

## Szenarien

Je Profil ein Szenario. Es passt genau auf die Spezifikationskennungen (BT-24), die die
Codeliste des Profils selbst erlaubt (`FACTUR-X_*_codedb.xml`, Liste der GuidelineIDs):

| Profil | Kennungen |
|---|---|
| MINIMUM | `urn:factur-x.eu:1p0:minimum`, `urn:zugferd.de:2p0:minimum` |
| BASIC WL | `urn:factur-x.eu:1p0:basicwl`, `urn:zugferd.de:2p0:basicwl` |
| BASIC | `urn:cen.eu:en16931:2017#compliant#urn:factur-x.eu:1p0:basic`, `…#compliant#urn:zugferd.de:2p0:basic` |
| EN 16931 | `urn:cen.eu:en16931:2017` |
| EXTENDED | `urn:cen.eu:en16931:2017#conformant#urn:factur-x.eu:1p0:extended`, `…#conformant#urn:zugferd.de:2p0:extended` |

Alles andere (XRechnung, reines EN 16931 in UBL, …) hat hier kein Szenario; dafür lädt der
Validator nach dieser Konfiguration `rules/xrechnung-3.0.2` (siehe dort zum Vorrang).

## Aktualisieren

Neues FeRD-Release: `Schema/<n>_Factur-X_…/` (XSDs + `_XSLT_*`) nach `ferd/Schema/` kopieren,
Ordner-/Dateinamen in `scenarios.xml` und `paths/` anpassen, Kennungen mit den
`*_codedb.xml` abgleichen, SHA-256 oben eintragen, `go test ./...`.
