# CII-DT-037
Steuerart (TypeCode) muss VAT sein

In CII muss bei jeder Steuerangabe (`ram:ApplicableTradeTax`, `ram:CategoryTradeTax`) die Steuerart `ram:TypeCode` den Wert `VAT` haben. Die EN 16931 kennt nur die Umsatzsteuer.
---
- `<ram:TypeCode>VAT</ram:TypeCode>` schreiben, in Großbuchstaben, auch in den Positionen und bei Nachlässen und Zuschlägen.

# CII-DT-097
Datum nicht im Format JJJJMMTT

Ein Datum mit `format="102"` muss genau acht Ziffern im Format `JJJJMMTT` haben, z.&nbsp;B. `20261206`.
---
- So schreiben: `<udt:DateTimeString format="102">20261206</udt:DateTimeString>`, ohne Bindestriche, Punkte oder Uhrzeit.

# CII-SR-009
Spezifikationskennung muss genau einmal vorkommen

`ram:GuidelineSpecifiedDocumentContextParameter` mit der Spezifikationskennung (BT-24) muss in `rsm:ExchangedDocumentContext` genau einmal vorhanden sein.
---
- Genau ein `ram:GuidelineSpecifiedDocumentContextParameter` mit `ram:ID` schreiben, siehe BR-01 für die Werte.

# CII-SR-010
Kennung im Spezifikationskontext muss genau einmal vorkommen

In `ram:GuidelineSpecifiedDocumentContextParameter` muss genau ein `ram:ID` stehen.
---
- Nur eine Kennung angeben.

# CII-SR-014
Rechnungsart (TypeCode) muss genau einmal vorkommen

In `rsm:ExchangedDocument` muss die Rechnungsart `ram:TypeCode` (BT-3) genau einmal vorhanden sein.
---
- Genau einen `ram:TypeCode` angeben, z.&nbsp;B. `380`.

# CII-SR-046
schemeID fehlt bei GlobalID

Eine globale Kennung (`ram:GlobalID`, z.&nbsp;B. GLN) muss immer mit Schema angegeben werden, im Attribut `schemeID`.
---
- `schemeID` ergänzen, z.&nbsp;B. `<ram:GlobalID schemeID="0088">4000001123452</ram:GlobalID>`, oder die Kennung als `ram:ID` ohne Schema schreiben.

# CII-SR-119
Nur Nachlässe auf Preisebene erlaubt

Am Bruttopreis einer Position (`ram:GrossPriceProductTradePrice`) sind nur Nachlässe vorgesehen (`ChargeIndicator` = `false`), keine Zuschläge. Das ist eine Warnung.
---
- Zuschläge als Positionszuschlag (BG-28) angeben.

# CII-SR-452
Nur eine Zahlungsbedingung erlaubt

In CII soll `ram:SpecifiedTradePaymentTerms` nur einmal vorkommen. In XRechnung ist das ein Fehler. Mehrere Bedingungen, z.&nbsp;B. Skontostufen, gehören als Zeilen in die eine Beschreibung.
---
- Alle Zahlungsbedingungen in einem `ram:SpecifiedTradePaymentTerms` zusammenfassen, mehrere Zeilen in `ram:Description`.

# CII-SR-453
Nur eine Beschreibung der Zahlungsbedingungen erlaubt

In `ram:SpecifiedTradePaymentTerms` soll `ram:Description` nur einmal vorkommen. In XRechnung ist das ein Fehler.
---
- Die Texte in einer `ram:Description` zusammenfassen, getrennt durch Zeilenumbrüche (auch für Skontozeilen nach BR-DE-18).

# CII-SR-454
Nur eine Steuerangabe in der Position erlaubt

Eine Position darf in CII nur ein `ram:ApplicableTradeTax` haben: Jede Position hat genau eine Steuerkategorie und einen Steuersatz. In XRechnung ist das ein Fehler.
---
- Positionen mit gemischten Steuersätzen in mehrere Positionen aufteilen.

# CII-SR-461
Nur ein Steuerdatum erlaubt

`ram:TaxPointDate` (BT-7) darf nur einmal vorkommen.
---
- Das Datum nur einmal angeben.

# CII-SR-462
Nur ein Code des Steuerdatums erlaubt

`ram:DueDateTypeCode` (BT-8) darf nur einmal vorkommen.
---
- Den Code nur einmal angeben.

# CII-SR-463
Nachlass oder Zuschlag ohne Kennzeichen

Jeder Nachlass bzw. Zuschlag (`ram:SpecifiedTradeAllowanceCharge`, BG-20/BG-21) braucht `ram:ChargeIndicator`, sonst ist nicht klar, ob abgezogen oder aufgeschlagen wird.
---
- `<ram:ChargeIndicator><udt:Indicator>false</udt:Indicator></ram:ChargeIndicator>` für Nachlässe, `true` für Zuschläge.

# CII-SR-465
Nur ein Ansprechpartner des Verkäufers erlaubt

Der Ansprechpartner des Verkäufers (BT-41) darf in der Rechnung nur einmal vorkommen. In XRechnung ist das ein Fehler.
---
- Nur ein `ram:DefinedTradeContact` beim Verkäufer schreiben.

# CII-SR-466
Nur ein Ansprechpartner des Käufers erlaubt

Der Ansprechpartner des Käufers (BT-56) darf in der Rechnung nur einmal vorkommen. In XRechnung ist das ein Fehler.
---
- Nur ein `ram:DefinedTradeContact` beim Käufer schreiben.

# CII-SR-467
Verschiedene Zahlungsarten in einer Rechnung

Alle Zahlungsanweisungen (`ram:SpecifiedTradeSettlementPaymentMeans`) einer CII-Rechnung müssen denselben Code der Zahlungsart (BT-81) haben. Mehrere Bankverbindungen sind erlaubt, verschiedene Zahlungsarten nicht.
---
- Eine Zahlungsart wählen. Mehrere Konten mit derselben Zahlungsart (z.&nbsp;B. zweimal `58`) sind möglich.

# CII-SR-468
Verschiedene Texte der Zahlungsart

Alle Zahlungsanweisungen einer CII-Rechnung müssen denselben Text der Zahlungsart (BT-82) haben.
---
- Den Text vereinheitlichen oder nur in der ersten Zahlungsanweisung angeben.

# CII-SR-470
IBAN und Kontonummer gleichzeitig angegeben

Für ein Konto (BT-84) darf entweder die IBAN (`ram:IBANID`) oder eine sonstige Kontonummer (`ram:ProprietaryID`) angegeben werden, nicht beides.
---
- Bei SEPA-Konten nur `ram:IBANID` schreiben.

# CII-SR-471
Steuerkategorie bei Nachlass oder Zuschlag fehlt

Jeder Nachlass bzw. Zuschlag auf Dokumentebene braucht in CII eine Steuerkategorie (`ram:CategoryTradeTax/ram:CategoryCode`, BT-95/BT-102).
---
- Kategorie und Steuersatz angeben, siehe BR-32 und BR-37.

# CII-SR-472
Steuersatz bei Nachlass oder Zuschlag fehlt

Jeder Nachlass bzw. Zuschlag auf Dokumentebene soll in CII einen Steuersatz haben (`ram:RateApplicablePercent`, BT-96/BT-103).
---
- Den Steuersatz angeben, bei Kategorie `O` weglassen.

# CII-SR-474
Mehrere Objektkennungen in einer Position

Eine Position darf höchstens einen Dokumentverweis mit `ram:TypeCode` `130` (Objektkennung, BT-128) enthalten. Das ist eine Warnung.
---
- Nur eine Objektkennung je Position angeben.

# CII-SR-475
Mehrere Beschreibungen im Zusatzdokument

Ein Zusatzdokument mit `ram:TypeCode` `916` darf nur eine Beschreibung (`ram:Name`, BT-123) haben.
---
- Für jedes Dokument ein eigenes `ram:AdditionalReferencedDocument` anlegen.

# CII-SR-476
Mehrere Anhänge im Zusatzdokument

Ein Zusatzdokument mit `ram:TypeCode` `916` darf nur einen eingebetteten Anhang (`ram:AttachmentBinaryObject`, BT-125) haben.
---
- Für jeden Anhang ein eigenes `ram:AdditionalReferencedDocument` anlegen.

# UBL-CR-001
UBL-Erweiterungen (UBLExtensions) nicht vorgesehen

Die Rechnung enthält `ext:UBLExtensions`. Die EN 16931 verwendet keine UBL-Erweiterungen; was darin steht, wird vom Empfänger nicht verarbeitet. Das ist eine Warnung.
---
- `ext:UBLExtensions` weglassen. Häufig steht darin eine Signatur oder Software-Information, die nicht gebraucht wird.

# UBL-CR-666
Zusatzdokument ist zugleich Objektkennung und Anhang

Ein `cac:AdditionalDocumentReference` mit Objektkennung (Typ `130`) darf keinen Anhang enthalten. Objektkennung und Zusatzdokument sind zwei verschiedene Dinge.
---
- Objektkennung und Anhang auf zwei `cac:AdditionalDocumentReference` aufteilen.

# UBL-CR-673
Zusatzdokument ist zugleich Objektkennung und Beschreibung

Ein `cac:AdditionalDocumentReference` mit Objektkennung (Typ `130`) darf keine Dokumentbeschreibung (`cbc:DocumentDescription`) enthalten.
---
- Die Beschreibung weglassen oder ein eigenes Zusatzdokument anlegen.

# UBL-DT-01
Betrag mit mehr als zwei Nachkommastellen (UBL)

Beträge dürfen in UBL höchstens zwei Nachkommastellen haben. Preise (`cbc:PriceAmount`) und Mengen sind davon ausgenommen.
---
- Beträge auf zwei Nachkommastellen runden, siehe auch BR-DEC.

# UBL-DT-06
Anhang ohne MIME-Typ

Ein eingebetteter Anhang (`cbc:EmbeddedDocumentBinaryObject`) braucht das Attribut `mimeCode`, z.&nbsp;B. `application/pdf`.
---
- `mimeCode` setzen, siehe BR-CL-24 für die erlaubten Werte.

# UBL-DT-07
Anhang ohne Dateinamen

Ein eingebetteter Anhang (`cbc:EmbeddedDocumentBinaryObject`) braucht das Attribut `filename`.
---
- `filename` setzen, z.&nbsp;B. `filename="lieferschein-4711.pdf"`.

# UBL-SR-07
Verweis auf vorherige Rechnung ohne Nummer

Ist ein Verweis auf eine vorherige Rechnung vorhanden (`cac:BillingReference`), muss die Nummer der Rechnung angegeben sein.
---
- `cac:BillingReference/cac:InvoiceDocumentReference/cbc:ID` ergänzen.

# UBL-SR-42
Zu viele Steuerangaben beim Verkäufer

Der Verkäufer darf höchstens zwei `cac:PartyTaxScheme` haben: einmal die USt-ID (`VAT`) und einmal die Steuernummer.
---
- Doppelte Einträge entfernen.

# UBL-SR-43
Schema nur bei Objektkennung erlaubt

Ein Schema (`schemeID`) an der Kennung eines Zusatzdokuments ist nur bei der Objektkennung erlaubt (Dokumenttyp `130` oder `50`).
---
- `schemeID` bei anderen Zusatzdokumenten weglassen.

# UBL-SR-44
Mehrere verschiedene Verwendungszwecke

Eine Rechnung darf nur einen Verwendungszweck (`cbc:PaymentID`, BT-83) haben. Er darf in mehreren Zahlungsanweisungen stehen, muss aber überall gleich sein.
---
- Überall denselben Verwendungszweck schreiben, meist die Rechnungsnummer.

# UBL-SR-47
Verschiedene Zahlungsarten in einer Rechnung

Alle `cac:PaymentMeans` einer Rechnung müssen denselben Code der Zahlungsart haben.
---
- Eine Zahlungsart wählen. Mehrere Konten mit derselben Zahlungsart sind möglich.

# UBL-SR-48
Position mit mehreren Steuerkategorien

Jede Position darf genau eine `cac:ClassifiedTaxCategory` haben.
---
- Positionen mit gemischten Steuersätzen aufteilen.

# UBL-SR-51
Adresse mit mehreren dritten Adresszeilen

Eine Adresse darf nur eine dritte Adresszeile (`cac:AddressLine`) haben.
---
- Zusätzliche Zeilen zusammenfassen.

# UBL-SR-53
Steuerschema ohne Steuernummer

Ist `cac:PartyTaxScheme/cac:TaxScheme/cbc:ID` angegeben, muss auch `cbc:CompanyID` mit der USt-ID oder Steuernummer da sein.
---
- `cbc:CompanyID` ergänzen oder das ganze `cac:PartyTaxScheme` weglassen.

# UBL-SR-54
Mehrere Karten (BG-18)

Eine Rechnung darf höchstens eine Zahlungskarte (`cac:CardAccount`) enthalten.
---
- Nur eine Karte angeben.

# UBL-SR-55
Mehrere Lastschriftmandate (BG-19)

Eine Rechnung darf höchstens ein Lastschriftmandat (`cac:PaymentMandate`) enthalten.
---
- Nur ein Mandat angeben.

# UBL-SR-56
Mehrere Vergabereferenzen (BT-17)

Eine Rechnung darf höchstens eine Vergabe- oder Losreferenz (`cac:OriginatorDocumentReference`) enthalten.
---
- Nur eine Referenz angeben.
