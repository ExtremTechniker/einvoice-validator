# BR-CO-03
Steuerdatum (BT-7) und Code des Steuerdatums (BT-8) gleichzeitig angegeben

Das Datum, an dem die Steuer entsteht, kann entweder als Datum (BT-7) oder als Code (BT-8, z.&nbsp;B. „Datum der Lieferung“) angegeben werden, aber nicht beides.
---
- Eines der beiden Felder weglassen. In Deutschland wird BT-7 selten gebraucht; meist genügt das Liefer- oder Leistungsdatum.

# BR-CO-04
Steuerkategorie der Position (BT-151) fehlt

Jede Rechnungsposition braucht eine Umsatzsteuerkategorie (BT-151), z.&nbsp;B. `S` für den Normalsatz, damit sie dem richtigen Eintrag der Steueraufschlüsselung zugeordnet werden kann.
---
- Kategorie und Steuersatz in jeder Position angeben.
- UBL: `cac:Item/cac:ClassifiedTaxCategory/cbc:ID` und `cbc:Percent`. CII: `ram:SpecifiedLineTradeSettlement/ram:ApplicableTradeTax/ram:CategoryCode` und `ram:RateApplicablePercent`.

# BR-CO-05
Grund und Code des Nachlasses widersprechen sich

Sind beim Nachlass auf Dokumentebene sowohl der Grund als Text (BT-97) als auch als Code (BT-98) angegeben, müssen beide dasselbe bedeuten.
---
- Nur eines von beiden angeben oder den Code passend zum Text wählen (UNTDID 5189, z.&nbsp;B. `95` Rabatt).

# BR-CO-06
Grund und Code des Zuschlags widersprechen sich

Sind beim Zuschlag auf Dokumentebene sowohl der Grund als Text (BT-104) als auch als Code (BT-105) angegeben, müssen beide dasselbe bedeuten.
---
- Nur eines von beiden angeben oder den Code passend zum Text wählen (UNTDID 7161, z.&nbsp;B. `FC` Frachtkosten).

# BR-CO-07
Grund und Code des Positionsnachlasses widersprechen sich

Sind beim Nachlass in einer Position sowohl Text (BT-139) als auch Code (BT-140) angegeben, müssen beide dasselbe bedeuten.
---
- Nur eines angeben oder beide aufeinander abstimmen.

# BR-CO-08
Grund und Code des Positionszuschlags widersprechen sich

Sind beim Zuschlag in einer Position sowohl Text (BT-144) als auch Code (BT-145) angegeben, müssen beide dasselbe bedeuten.
---
- Nur eines angeben oder beide aufeinander abstimmen.

# BR-CO-09
USt-ID ohne gültiges Länderkürzel

Umsatzsteuer-IDs von Verkäufer (BT-31), Steuervertreter (BT-63) und Käufer (BT-48) müssen mit dem zweistelligen Länderkürzel beginnen, z.&nbsp;B. `DE123456789`. Griechenland verwendet `EL`.

Häufige Ursache: Im Feld für die USt-ID steht die deutsche Steuernummer (z.&nbsp;B. `123/456/78901`) oder die USt-ID ohne `DE`.
---
- Die USt-ID mit Länderkürzel und ohne Leerzeichen schreiben.
- Die Steuernummer nicht als USt-ID kennzeichnen: In UBL eigenes `cac:PartyTaxScheme` ohne `VAT`, in CII `schemeID="FC"` statt `"VA"`.

# BR-CO-10
Summe der Positionen (BT-106) stimmt nicht

Die Summe der Nettobeträge aller Positionen (BT-106) muss genau der Summe der einzelnen Positionsbeträge (BT-131) entsprechen, auf den Cent.

BR-CO-10 ist einer der häufigsten Fehler überhaupt. Typische Ursachen:

- Die Summe wird aus ungerundeten Positionsbeträgen berechnet, die Positionen aber gerundet geschrieben.
- Nachlässe oder Zuschläge auf Dokumentebene sind in BT-106 schon eingerechnet. Sie gehören erst in BT-109 (BR-CO-13).
- Textpositionen oder Zwischensummen werden als eigene Positionen mitgeschrieben oder fehlen in der Summe.
---
- BT-106 als Summe der **gerundeten** Positionsbeträge berechnen.
- Nachlässe und Zuschläge auf Dokumentebene nicht in BT-106 einrechnen.
- Zwischensummen und reine Textzeilen nicht als Positionen ausgeben.

```text
Position 1:  3 × 19,99 = 59,97
Position 2:  1 × 40,00 = 40,00
BT-106 (Summe Positionen) = 99,97
```

- UBL: `cac:LegalMonetaryTotal/cbc:LineExtensionAmount`. CII: `ram:SpecifiedTradeSettlementHeaderMonetarySummation/ram:LineTotalAmount`.

# BR-CO-11
Summe der Nachlässe (BT-107) stimmt nicht

Die Summe der Nachlässe auf Dokumentebene (BT-107) muss genau der Summe der einzelnen Nachlassbeträge (BT-92) entsprechen.
---
- BT-107 aus den gerundeten Einzelbeträgen berechnen.
- Positionsnachlässe (BG-27) gehören nicht dazu; sie stecken schon im Positionsbetrag.
- Gibt es keine Nachlässe auf Dokumentebene, BT-107 weglassen oder `0.00` schreiben.
- UBL: `cac:LegalMonetaryTotal/cbc:AllowanceTotalAmount`. CII: `ram:AllowanceTotalAmount`.

# BR-CO-12
Summe der Zuschläge (BT-108) stimmt nicht

Die Summe der Zuschläge auf Dokumentebene (BT-108) muss genau der Summe der einzelnen Zuschlagsbeträge (BT-99) entsprechen.
---
- BT-108 aus den gerundeten Einzelbeträgen berechnen.
- Positionszuschläge (BG-28) gehören nicht dazu.
- UBL: `cac:LegalMonetaryTotal/cbc:ChargeTotalAmount`. CII: `ram:ChargeTotalAmount`.

# BR-CO-13
Gesamtbetrag ohne Umsatzsteuer (BT-109) stimmt nicht

Der Nettogesamtbetrag (BT-109) muss genau so berechnet sein: Summe der Positionen (BT-106) minus Summe der Nachlässe (BT-107) plus Summe der Zuschläge (BT-108).

```text
BT-109 = BT-106 − BT-107 + BT-108
```

Häufige Ursache: Ein Rabatt ist im Gesamtbetrag abgezogen, aber nicht als Nachlass (BG-20) in der Rechnung angegeben, oder Versandkosten sind enthalten, aber nicht als Zuschlag (BG-21).
---
- Jeden Rabatt und jeden Zuschlag auf Dokumentebene als eigenen Nachlass bzw. Zuschlag angeben.
- BT-109 nach der Formel aus den gerundeten Summen berechnen.
- UBL: `cac:LegalMonetaryTotal/cbc:TaxExclusiveAmount`. CII: `ram:TaxBasisTotalAmount`.

# BR-CO-14
Umsatzsteuer gesamt (BT-110) stimmt nicht

Der Steuergesamtbetrag (BT-110) muss genau der Summe der Steuerbeträge aller Einträge der Steueraufschlüsselung (BT-117) entsprechen.
---
- BT-110 als Summe der gerundeten Steuerbeträge je Kategorie und Steuersatz berechnen.
- Nicht die Steuer der einzelnen Positionen summieren: Die Steuer wird je Steuersatz auf die Bemessungsgrundlage berechnet (siehe BR-S-09).
- UBL: `cac:TaxTotal/cbc:TaxAmount`. CII: `ram:TaxTotalAmount` mit `currencyID` der Rechnungswährung.

# BR-CO-15
Gesamtbetrag mit Umsatzsteuer (BT-112) stimmt nicht

Der Bruttogesamtbetrag (BT-112) muss genau Netto (BT-109) plus Umsatzsteuer (BT-110) sein.

```text
BT-112 = BT-109 + BT-110
```
---
- BT-112 aus den beiden gerundeten Beträgen addieren, nicht separat aus den Positionen berechnen.
- Prüfen, ob BT-110 fehlt (z.&nbsp;B. in CII ohne `currencyID`) und deshalb als 0 gewertet wird.
- UBL: `cac:LegalMonetaryTotal/cbc:TaxInclusiveAmount`. CII: `ram:GrandTotalAmount`.

# BR-CO-16
Zahlbetrag (BT-115) stimmt nicht

Der Zahlbetrag (BT-115) muss genau so berechnet sein: Bruttobetrag (BT-112) minus bereits gezahlt (BT-113) plus Rundungsbetrag (BT-114).

```text
BT-115 = BT-112 − BT-113 + BT-114
```

Häufige Ursache: Abschlagszahlungen oder Skonto werden vom Zahlbetrag abgezogen, ohne als bereits gezahlter Betrag (BT-113) angegeben zu sein. Skonto gehört nicht in den Zahlbetrag, sondern in die Zahlungsbedingungen (siehe BR-DE-18).
---
- Geleistete Anzahlungen in BT-113 angeben.
- Den Zahlbetrag nach der Formel berechnen.
- In der XRechnung-Extension mit Zahlungen Dritter gilt BR-DEX-09.
- UBL: `cac:LegalMonetaryTotal/cbc:PayableAmount`. CII: `ram:DuePayableAmount`.

# BR-CO-17
Steuerbetrag einer Kategorie stimmt nicht

In jedem Eintrag der Steueraufschlüsselung muss der Steuerbetrag (BT-117) gleich Bemessungsgrundlage (BT-116) × Steuersatz (BT-119) / 100 sein, auf zwei Nachkommastellen gerundet.

```text
1.234,56 € × 19 % = 234,5664 → 234,57 €
```
---
- Den Steuerbetrag je Steuersatz aus der Bemessungsgrundlage berechnen und kaufmännisch runden.
- Nicht die Steuerbeträge der Positionen aufsummieren; das weicht oft um einen Cent ab.

# BR-CO-18
Steueraufschlüsselung (BG-23) fehlt

Jede Rechnung braucht mindestens einen Eintrag in der Umsatzsteueraufschlüsselung (BG-23), auch wenn keine Steuer anfällt.
---
- Für jede Steuerkategorie und jeden Steuersatz einen Eintrag mit Bemessungsgrundlage, Steuerbetrag, Kategorie und Satz anlegen.
- UBL: `cac:TaxTotal/cac:TaxSubtotal`. CII: `ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax`.

# BR-CO-19
Rechnungszeitraum ohne Beginn und Ende

Ist ein Rechnungszeitraum angegeben (BG-14), muss er mindestens einen Beginn (BT-73) oder ein Ende (BT-74) haben.
---
- Beginn und Ende angeben oder den leeren Zeitraum weglassen.

# BR-CO-20
Positionszeitraum ohne Beginn und Ende

Ist bei einer Position ein Zeitraum angegeben (BG-26), muss er mindestens einen Beginn (BT-134) oder ein Ende (BT-135) haben.
---
- Beginn und Ende angeben oder den leeren Zeitraum weglassen.

# BR-CO-21
Nachlass ohne Grund

Jeder Nachlass auf Dokumentebene (BG-20) braucht einen Grund als Text (BT-97), als Code (BT-98) oder beides.
---
- Einen Grund ergänzen, z.&nbsp;B. „Rabatt“.

# BR-CO-22
Zuschlag ohne Grund

Jeder Zuschlag auf Dokumentebene (BG-21) braucht einen Grund als Text (BT-104), als Code (BT-105) oder beides.
---
- Einen Grund ergänzen, z.&nbsp;B. „Versandkosten“.

# BR-CO-23
Positionsnachlass ohne Grund

Jeder Nachlass in einer Position (BG-27) braucht einen Grund als Text (BT-139), als Code (BT-140) oder beides.
---
- Einen Grund ergänzen.

# BR-CO-24
Positionszuschlag ohne Grund

Jeder Zuschlag in einer Position (BG-28) braucht einen Grund als Text (BT-144), als Code (BT-145) oder beides.
---
- Einen Grund ergänzen.

# BR-CO-25
Fälligkeit oder Zahlungsbedingungen fehlen

Ist der Zahlbetrag (BT-115) positiv, muss die Rechnung ein Fälligkeitsdatum (BT-9) oder Zahlungsbedingungen (BT-20) enthalten.
---
- Ein Fälligkeitsdatum oder einen Text wie „Zahlbar innerhalb von 14 Tagen“ angeben.
- UBL: `cbc:DueDate` bzw. `cac:PaymentTerms/cbc:Note`. CII: `ram:SpecifiedTradePaymentTerms/ram:DueDateDateTime` bzw. `ram:Description`.

# BR-CO-26
Keine Kennung des Verkäufers

Damit der Käufer den Lieferanten automatisch erkennen kann, muss mindestens eine Kennung des Verkäufers angegeben sein: Verkäuferkennung (BT-29), Registernummer (BT-30, z.&nbsp;B. Handelsregisternummer) oder Umsatzsteuer-ID (BT-31).
---
- Die USt-ID angeben (am einfachsten) oder die Handelsregisternummer bzw. eine Lieferantennummer.

# BR-CL-01
Rechnungsart (BT-3) nicht aus der Codeliste

Die Rechnungsart (BT-3) muss ein Rechnungs- oder Gutschriftcode aus UNTDID 1001 sein, z.&nbsp;B. `380` (Rechnung), `381` (Gutschrift), `384` (korrigierte Rechnung), `389` (Self-billing) oder `326` (Teilrechnung).
---
- Einen gültigen Code eintragen. Für XRechnung siehe auch BR-DE-17.

# BR-CL-03
Währung (currencyID) nicht aus ISO 4217

Das Attribut `currencyID` an Beträgen muss ein dreistelliger Währungscode nach ISO 4217 sein, z.&nbsp;B. `EUR`.
---
- `EUR` statt `€`, `Euro` oder `eur` schreiben.

# BR-CL-04
Rechnungswährung (BT-5) nicht aus ISO 4217

Die Rechnungswährung (BT-5) muss ein dreistelliger Code nach ISO 4217 sein, z.&nbsp;B. `EUR`.
---
- `EUR` in Großbuchstaben eintragen.

# BR-CL-05
Steuerwährung (BT-6) nicht aus ISO 4217

Die Steuerwährung (BT-6) muss ein dreistelliger Code nach ISO 4217 sein.
---
- Einen gültigen Code eintragen oder BT-6 weglassen, wenn sie der Rechnungswährung entspricht.

# BR-CL-06
Code des Steuerdatums (BT-8) ungültig

Der Code für den Zeitpunkt der Steuerentstehung (BT-8) muss aus einer Einschränkung von UNTDID 2005/2475 stammen: in UBL `3` (Rechnungsdatum), `35` (Lieferdatum) oder `432` (Zahlungsdatum), in CII `5`, `29` oder `72`.
---
- Einen gültigen Code eintragen oder das Feld weglassen.

# BR-CL-07
Schema der Objektkennung (BT-18) ungültig

Das Schema der Objektkennung (BT-18, Attribut `schemeID`) muss aus UNTDID 1153 stammen.
---
- Einen gültigen Code eintragen oder `schemeID` weglassen.

# BR-CL-08
Betreffcode der Bemerkung (BT-21) ungültig

Der Betreffcode einer Bemerkung (BT-21) muss aus UNTDID 4451 stammen, z.&nbsp;B. `AAI` (allgemeine Information), `REG` (Registerangaben) oder `SUR` (Anmerkungen des Verkäufers).
---
- Einen gültigen Code verwenden oder den Code weglassen und nur den Text schreiben.

# BR-CL-10
Schema einer Kennung nicht aus ISO 6523

Das Schema einer Kennung (Attribut `schemeID`, z.&nbsp;B. bei der Verkäufer- oder Käuferkennung) muss ein Code der ISO-6523-ICD-Liste sein, z.&nbsp;B. `0088` (GLN). In der XRechnung-Extension ist das nur ein Hinweis (siehe BR-DEX-04).
---
- Einen gültigen ICD-Code verwenden oder `schemeID` weglassen. Eigene Kundennummern brauchen kein Schema.

# BR-CL-11
Schema einer Registernummer nicht aus ISO 6523

Das Schema einer Registernummer (BT-30, BT-47, BT-61, Attribut `schemeID`) muss ein Code der ISO-6523-ICD-Liste sein.
---
- `schemeID` weglassen, wenn kein passender Code existiert. Die Handelsregisternummer kann ohne Schema angegeben werden.

# BR-CL-13
Schema der Artikelklassifizierung nicht aus UNTDID 7143

Das Schema einer Artikelklassifizierung (BT-158, Attribut `listID`) muss aus UNTDID 7143 stammen, z.&nbsp;B. `HS`, `STI` oder `TST`.
---
- Einen gültigen Code eintragen oder die Klassifizierung weglassen.

# BR-CL-14
Ländercode nicht aus ISO 3166-1

Ländercodes in Anschriften müssen zweistellige Codes nach ISO 3166-1 alpha-2 sein, z.&nbsp;B. `DE`, `AT`, `CH`.
---
- `DE` statt `Deutschland`, `D` oder `DEU` schreiben.

# BR-CL-15
Ländercode nicht aus ISO 3166-1

Der Ländercode (z.&nbsp;B. das Herkunftsland eines Artikels) muss ein zweistelliger Code nach ISO 3166-1 alpha-2 sein.
---
- Den zweistelligen Code verwenden, z.&nbsp;B. `DE`.

# BR-CL-16
Zahlungsart (BT-81) nicht aus UNTDID 4461

Der Code der Zahlungsart (BT-81) muss aus UNTDID 4461 stammen. Häufige Codes: `10` (bar), `30` (Überweisung), `48` (Kartenzahlung), `49` (Lastschrift), `57` (Dauerauftrag), `58` (SEPA-Überweisung), `59` (SEPA-Lastschrift), `ZZZ` (vereinbart).
---
- Einen gültigen Code eintragen.

# BR-CL-17
Steuerkategorie nicht aus UNCL 5305

Der Code der Steuerkategorie muss aus der Liste UNCL 5305 stammen: `S`, `Z`, `E`, `AE`, `K`, `G`, `O`, `L`, `M` oder `B`.
---
- Einen gültigen Code eintragen. Häufige Fehler: `VAT` als Kategorie, `19` statt `S`, Kleinbuchstaben.

# BR-CL-18
Steuerkategorie nicht aus UNCL 5305

Der Code der Steuerkategorie muss aus der Liste UNCL 5305 stammen: `S`, `Z`, `E`, `AE`, `K`, `G`, `O`, `L`, `M` oder `B`.
---
- Einen gültigen Code eintragen.

# BR-CL-19
Code des Nachlassgrunds nicht aus UNCL 5189

Der Code für den Grund eines Nachlasses (BT-98, BT-140) muss aus UNCL 5189 stammen, z.&nbsp;B. `95` (Rabatt) oder `100` (Sonderabsprache).
---
- Einen gültigen Code verwenden oder nur den Grund als Text angeben.

# BR-CL-20
Code des Zuschlagsgrunds nicht aus UNCL 7161

Der Code für den Grund eines Zuschlags (BT-105, BT-145) muss aus UNCL 7161 stammen, z.&nbsp;B. `FC` (Frachtkosten) oder `ABL` (Verpackung).
---
- Einen gültigen Code verwenden oder nur den Grund als Text angeben.

# BR-CL-21
Schema der Artikelkennung (BT-157) nicht aus ISO 6523

Das Schema der standardisierten Artikelkennung (BT-157) muss ein Code der ISO-6523-ICD-Liste sein; für GTIN `0160`. In XRechnung ist das nur eine Warnung.
---
- Für GTIN/EAN `schemeID="0160"` setzen.

# BR-CL-22
Code des Befreiungsgrunds (BT-121) nicht aus der VATEX-Liste

Der Code für den Grund einer Steuerbefreiung (BT-121) muss aus der VATEX-Codeliste stammen, z.&nbsp;B. `VATEX-EU-AE` (Reverse Charge) oder `VATEX-EU-IC` (innergemeinschaftliche Lieferung).
---
- Einen gültigen VATEX-Code verwenden oder den Grund nur als Text (BT-120) angeben.

# BR-CL-23
Mengeneinheit nicht aus UN/ECE Recommendation 20

Die Mengeneinheit (Attribut `unitCode`) muss ein Code nach UN/ECE Recommendation 20 (mit Rec 21) sein. Häufige Codes: `H87` (Stück), `C62` (Einheit), `XPP` (Packstück), `HUR` (Stunde), `DAY` (Tag), `MON` (Monat), `KGM` (Kilogramm), `LTR` (Liter), `MTR` (Meter), `MTK` (Quadratmeter), `KWH` (Kilowattstunde), `LS` (Pauschale). In XRechnung ist das nur eine Warnung.
---
- Interne Einheiten auf UN/ECE-Codes abbilden: „Stk“ → `H87`, „h“ → `HUR`, „pauschal“ → `LS`.
- Großschreibung beachten.

# BR-CL-24
MIME-Typ des Anhangs nicht erlaubt

Eingebettete Anhänge (BT-125) brauchen einen MIME-Typ (Attribut `mimeCode`) aus dieser Liste: `application/pdf`, `image/png`, `image/jpeg`, `text/csv`, `application/vnd.openxmlformats-officedocument.spreadsheetml.sheet` (Excel) oder `application/vnd.oasis.opendocument.spreadsheet` (ODS).
---
- Den Anhang in ein erlaubtes Format umwandeln, z.&nbsp;B. Word-Dokumente als PDF.
- Den MIME-Typ korrekt schreiben, z.&nbsp;B. `application/pdf` statt `pdf`.

# BR-CL-25
Schema der elektronischen Adresse nicht aus der EAS-Liste

Das Schema einer elektronischen Adresse (BT-34, BT-49, Attribut `schemeID`) muss aus der EAS-Codeliste (Electronic Address Scheme) stammen, z.&nbsp;B. `EM` (E-Mail), `0204` (Leitweg-ID) oder `0088` (GLN).
---
- Einen gültigen EAS-Code setzen. Für E-Mail-Adressen `EM`.

# BR-CL-26
Schema der Lieferortkennung nicht aus ISO 6523

Das Schema der Kennung des Lieferorts (BT-71) muss ein Code der ISO-6523-ICD-Liste sein, z.&nbsp;B. `0088` (GLN).
---
- Einen gültigen Code eintragen oder `schemeID` weglassen.
