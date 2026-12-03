# Regelwerk XRechnung 3.0.2 / EN 16931 (KoSIT)

Prüfkonfiguration der Koordinierungsstelle für IT-Standards (KoSIT):
https://github.com/itplr-kosit/validator-configuration-xrechnung, Release `v2026-08-31`,
Archiv `xrechnung-3.0.2-validator-configuration-2026-08-31.zip`
(SHA-256 `2530cd107c414511c5d0462ec10f886910395abfca820db82e83d70bf01221a8`).

Übernommen: `scenarios.xml`, `resources/`, `README.md`, `CHANGELOG.md` — **unverändert**.
Nicht übernommen: `docs/` und die Kopien `EN16931-CII-validation.xsl` / `EN16931-UBL-validation.xsl`
im Hauptordner (identisch mit denen unter `resources/`, nicht referenziert).

Szenarien: XRechnung (CIUS), XRechnung Extension und XRechnung CVD für UBL Invoice, UBL
CreditNote und CII sowie reines EN 16931 (UBL Invoice, UBL CreditNote, CII).

## Bestandteile und Lizenzen

Das Release-Archiv selbst enthält keine Lizenzdateien; sie liegen in `licenses/`:

| Teil | Herkunft | Lizenz |
|---|---|---|
| `scenarios.xml`, `resources/*report.xsl`, `resources/xsd/` | KoSIT, validator-configuration-xrechnung | Apache 2.0 (`licenses/KoSIT-LICENSE`, `licenses/KoSIT-NOTICE`) |
| `resources/xrechnung/3.0.2/` | KoSIT, https://github.com/itplr-kosit/xrechnung-schematron (Schematron 2.6.0) | Apache 2.0 (`licenses/KoSIT-LICENSE`) |
| `resources/*/xsl/EN16931-*-validation.xsl` | CEN/TC 434, https://github.com/ConnectingEurope/eInvoicing-EN16931 (validation-1.3.16) | EUPL 1.2 (`licenses/CEN-EN16931-EUPL-1.2.txt`) |
| `resources/ubl/2.1/xsd/` | OASIS UBL 2.1, https://docs.oasis-open.org/ubl/os-UBL-2.1/ | © OASIS Open 2013, OASIS IPR Policy (https://www.oasis-open.org/policies-guidelines/ipr/); Kopien unverändert mit Copyright-Hinweis in jeder Datei |
| `resources/cii/16b/xsd/` | UN/CEFACT Cross Industry Invoice D16B | © UN/CEFACT 2016; Kopieren und Weitergeben laut Hinweis in jeder Datei erlaubt, solange er erhalten bleibt und die Datei nicht geändert wird |

Die Schematron-Regeln von CEN und KoSIT verwenden Begriffe der EN 16931-1, wiedergegeben mit
Erlaubnis des CEN; CEN übernimmt keine Haftung für ihre Nutzung.

## Zusammenspiel mit ZUGFeRD

Der Validator lädt `rules/zugferd-2.5.2` vor dieser Konfiguration. Passt eine Rechnung auf
Szenarien beider Konfigurationen (reines EN 16931 in CII, `urn:cen.eu:en16931:2017`), gilt das
ZUGFeRD-Szenario (Profil EN 16931/Comfort, FeRD-Regeln). Innerhalb einer Konfiguration bleibt es
bei KoSITs Regel: passen mehrere Szenarien, wird die Rechnung abgelehnt.

## Aktualisieren

Neues Release entpacken, `scenarios.xml`, `resources/`, `README.md`, `CHANGELOG.md` ersetzen,
Lizenzlage der Bestandteile prüfen, Ordnername und `rules/embed.go` anpassen, SHA-256 oben
eintragen, `go test ./...` und den Abgleich mit KoSIT laufen lassen.
