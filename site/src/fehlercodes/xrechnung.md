# BR-DE-1
Zahlungsanweisungen (BG-16) fehlen

Eine XRechnung muss immer sagen, wie bezahlt werden soll. Dafür gibt es die Gruppe „Payment instructions“ (BG-16) mit mindestens dem Code der Zahlungsart (BT-81). Die EN 16931 allein verlangt das nicht, die KoSIT schreibt es für XRechnung aber vor.

Häufige Ursache: Die Software schreibt die Bankverbindung nur in den Freitext oder lässt die Zahlungsangaben weg, wenn die Rechnung schon bezahlt ist.
---
- Eine Zahlungsart mit Code aus UNTDID 4461 angeben, z.&nbsp;B. `58` (SEPA-Überweisung), `30` (Überweisung), `59` (SEPA-Lastschrift) oder `48` (Kartenzahlung).
- Bei Überweisung die IBAN in BT-84 mitgeben (siehe BR-DE-23-a), bei Lastschrift Mandat und Gläubiger-ID (BR-DE-25-a).
- Ist die Rechnung schon bezahlt, trotzdem die verwendete Zahlungsart angeben und den gezahlten Betrag in BT-113 ausweisen.

```xml
<!-- UBL -->
<cac:PaymentMeans>
  <cbc:PaymentMeansCode>58</cbc:PaymentMeansCode>
  <cac:PayeeFinancialAccount>
    <cbc:ID>DE02120300000000202051</cbc:ID>
  </cac:PayeeFinancialAccount>
</cac:PaymentMeans>
```

```xml
<!-- CII -->
<ram:SpecifiedTradeSettlementPaymentMeans>
  <ram:TypeCode>58</ram:TypeCode>
  <ram:PayeePartyCreditorFinancialAccount>
    <ram:IBANID>DE02120300000000202051</ram:IBANID>
  </ram:PayeePartyCreditorFinancialAccount>
</ram:SpecifiedTradeSettlementPaymentMeans>
```

# BR-DE-2
Kontaktdaten des Verkäufers (BG-6) fehlen

XRechnung verlangt einen Ansprechpartner beim Rechnungssteller: die Gruppe „Seller contact“ (BG-6). Darin müssen Name bzw. Stelle (BT-41), Telefonnummer (BT-42) und E-Mail-Adresse (BT-43) stehen (BR-DE-5, BR-DE-6, BR-DE-7). Der Rechnungsempfänger soll bei Rückfragen jemanden erreichen können.
---
- In der Rechnungssoftware einen Ansprechpartner mit Name, Telefon und E-Mail hinterlegen, z.&nbsp;B. die Buchhaltung.
- UBL: `cac:AccountingSupplierParty/cac:Party/cac:Contact` mit `cbc:Name`, `cbc:Telephone` und `cbc:ElectronicMail`.
- CII: `ram:SellerTradeParty/ram:DefinedTradeContact` mit `ram:PersonName` (oder `ram:DepartmentName`), `ram:TelephoneUniversalCommunication/ram:CompleteNumber` und `ram:EmailURIUniversalCommunication/ram:URIID`.

# BR-DE-3
Ort des Verkäufers (BT-37) fehlt

In der Anschrift des Verkäufers muss bei XRechnung der Ort (BT-37) stehen. Die EN 16931 verlangt in der Anschrift nur den Ländercode; die KoSIT macht Ort und Postleitzahl (BR-DE-4) zur Pflicht.
---
- Den Ort in den Firmenstammdaten bzw. im Rechnungsformular eintragen.
- UBL: `cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:CityName`.
- CII: `ram:SellerTradeParty/ram:PostalTradeAddress/ram:CityName`.

# BR-DE-4
Postleitzahl des Verkäufers (BT-38) fehlt

In der Anschrift des Verkäufers muss bei XRechnung die Postleitzahl (BT-38) stehen, zusätzlich zum Ort (BR-DE-3) und zum Ländercode (BR-09).
---
- Die Postleitzahl in den Firmenstammdaten eintragen.
- UBL: `cac:AccountingSupplierParty/cac:Party/cac:PostalAddress/cbc:PostalZone`.
- CII: `ram:SellerTradeParty/ram:PostalTradeAddress/ram:PostcodeCode`.

# BR-DE-5
Ansprechpartner des Verkäufers (BT-41) fehlt

Im Kontakt des Verkäufers (BG-6) muss bei XRechnung ein Name stehen: eine Person oder eine Stelle wie „Buchhaltung“ (BT-41).
---
- Einen Ansprechpartner hinterlegen; eine Abteilung genügt.
- UBL: `cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Name`.
- CII: `ram:SellerTradeParty/ram:DefinedTradeContact/ram:PersonName` oder `ram:DepartmentName`.

# BR-DE-6
Telefonnummer des Verkäufers (BT-42) fehlt

Im Kontakt des Verkäufers (BG-6) muss bei XRechnung eine Telefonnummer stehen (BT-42). Sie soll mindestens drei Ziffern enthalten (BR-DE-27).
---
- Eine Telefonnummer für Rückfragen hinterlegen, z.&nbsp;B. `+49 211 123456`.
- UBL: `cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:Telephone`.
- CII: `ram:SellerTradeParty/ram:DefinedTradeContact/ram:TelephoneUniversalCommunication/ram:CompleteNumber`.

# BR-DE-7
E-Mail-Adresse des Verkäufers (BT-43) fehlt

Im Kontakt des Verkäufers (BG-6) muss bei XRechnung eine E-Mail-Adresse stehen (BT-43). Sie wird auf ein gültiges Format geprüft (BR-DE-28).
---
- Eine E-Mail-Adresse für Rückfragen hinterlegen, z.&nbsp;B. `buchhaltung@firma.de`.
- UBL: `cac:AccountingSupplierParty/cac:Party/cac:Contact/cbc:ElectronicMail`.
- CII: `ram:SellerTradeParty/ram:DefinedTradeContact/ram:EmailURIUniversalCommunication/ram:URIID`.

# BR-DE-8
Ort des Käufers (BT-52) fehlt

In der Anschrift des Käufers muss bei XRechnung der Ort (BT-52) stehen.
---
- Den Ort in den Kundenstammdaten eintragen.
- UBL: `cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:CityName`.
- CII: `ram:BuyerTradeParty/ram:PostalTradeAddress/ram:CityName`.

# BR-DE-9
Postleitzahl des Käufers (BT-53) fehlt

In der Anschrift des Käufers muss bei XRechnung die Postleitzahl (BT-53) stehen.
---
- Die Postleitzahl in den Kundenstammdaten eintragen. Behörden haben oft eine Postfach-PLZ, die ebenfalls zulässig ist.
- UBL: `cac:AccountingCustomerParty/cac:Party/cac:PostalAddress/cbc:PostalZone`.
- CII: `ram:BuyerTradeParty/ram:PostalTradeAddress/ram:PostcodeCode`.

# BR-DE-10
Ort der Lieferanschrift (BT-77) fehlt

Enthält die Rechnung eine Lieferanschrift (BG-15), muss darin bei XRechnung der Ort (BT-77) stehen.
---
- Den Ort der Lieferanschrift ergänzen oder die Lieferanschrift ganz weglassen, wenn sie nicht gebraucht wird.
- UBL: `cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:CityName`.
- CII: `ram:ShipToTradeParty/ram:PostalTradeAddress/ram:CityName`.

# BR-DE-11
Postleitzahl der Lieferanschrift (BT-78) fehlt

Enthält die Rechnung eine Lieferanschrift (BG-15), muss darin bei XRechnung die Postleitzahl (BT-78) stehen.
---
- Die Postleitzahl der Lieferanschrift ergänzen oder die Lieferanschrift weglassen.
- UBL: `cac:Delivery/cac:DeliveryLocation/cac:Address/cbc:PostalZone`.
- CII: `ram:ShipToTradeParty/ram:PostalTradeAddress/ram:PostcodeCode`.

# BR-DE-14
Steuersatz in der Steueraufschlüsselung (BT-119) fehlt

Jeder Eintrag der Umsatzsteueraufschlüsselung (BG-23) muss bei XRechnung einen Steuersatz (BT-119) haben. Das gilt auch für Kategorien ohne Steuer wie `E`, `AE`, `K` oder `G`: Dort ist der Satz `0`.
---
- In jedem Eintrag der Steueraufschlüsselung den Prozentsatz angeben, z.&nbsp;B. `19`, `7` oder `0`.
- UBL: `cac:TaxTotal/cac:TaxSubtotal/cac:TaxCategory/cbc:Percent`.
- CII: `ram:ApplicableHeaderTradeSettlement/ram:ApplicableTradeTax/ram:RateApplicablePercent`.

# BR-DE-15
Käuferreferenz oder Leitweg-ID (BT-10) fehlt

Jede XRechnung braucht eine Käuferreferenz (BT-10, „Buyer reference“). Bei Rechnungen an öffentliche Auftraggeber ist das die [Leitweg-ID](/leitweg-id.html), mit der die Rechnung an die richtige Stelle weitergeleitet wird, z.&nbsp;B. `04011000-12345-03`. Fehlt sie, wird die Rechnung abgelehnt.

BR-DE-15 ist einer der häufigsten Fehler bei XRechnungen. Er tritt oft auf, wenn eine Software für Geschäftskunden plötzlich XRechnungen erzeugt, ohne dass im Kundenstamm eine Referenz hinterlegt ist.
---
- Bei öffentlichen Auftraggebern die Leitweg-ID beim Auftraggeber erfragen (sie steht oft in der Bestellung oder im Vertrag) und im Kundenstamm hinterlegen.
- Bei Geschäftskunden eine mit dem Kunden vereinbarte Referenz eintragen, z.&nbsp;B. Bestellnummer, Kostenstelle oder Name des Bestellers.
- Verlangt der Geschäftskunde keine XRechnung, ist eine ZUGFeRD-Rechnung (Profil EN 16931) eine Alternative: Dort ist BT-10 keine Pflicht.

```xml
<!-- UBL -->
<cbc:BuyerReference>04011000-12345-03</cbc:BuyerReference>
```

```xml
<!-- CII -->
<ram:ApplicableHeaderTradeAgreement>
  <ram:BuyerReference>04011000-12345-03</ram:BuyerReference>
  ...
</ram:ApplicableHeaderTradeAgreement>
```

# BR-DE-16
Umsatzsteuer-ID oder Steuernummer des Verkäufers fehlt

Wenn die Rechnung Umsatzsteuerkategorien wie `S`, `Z`, `E`, `AE`, `K`, `G`, `L` oder `M` verwendet, muss der Verkäufer steuerlich identifizierbar sein: mit Umsatzsteuer-ID (BT-31), Steuernummer (BT-32) oder einem Steuervertreter (BG-11). Das entspricht auch den Pflichtangaben einer Rechnung nach § 14 UStG.
---
- Die USt-ID (`DE…`) oder die Steuernummer des Unternehmens in den Stammdaten hinterlegen.
- UBL: USt-ID in `cac:PartyTaxScheme/cbc:CompanyID` mit `cac:TaxScheme/cbc:ID` = `VAT`; Steuernummer ebenso mit `cbc:ID` ungleich `VAT`, z.&nbsp;B. `FC`.
- CII: `ram:SellerTradeParty/ram:SpecifiedTaxRegistration/ram:ID` mit `schemeID="VA"` (USt-ID) oder `schemeID="FC"` (Steuernummer).

# BR-DE-17
Rechnungsart (BT-3) nicht für XRechnung vorgesehen

Die Rechnungsart (BT-3) soll bei XRechnung einer dieser Codes aus UNTDID 1001 sein: `380` (Rechnung), `381` (Gutschrift im Sinne einer Rechnungskorrektur), `384` (korrigierte Rechnung), `389` (Gutschrift im Sinne des Umsatzsteuerrechts, Self-billing), `326` (Teilrechnung), `875`, `876` und `877` (Abschlags-, Teilschluss- und Schlussrechnung Bau). Andere Codes sind nach EN 16931 erlaubt, werden aber mit einer Warnung gemeldet.
---
- Den Code der Rechnungsart auf einen der genannten Werte umstellen; für eine normale Rechnung `380`.
- Eine Warnung führt nicht zur Ablehnung. Wird ein anderer Code wirklich gebraucht, das mit dem Empfänger klären.

# BR-DE-18
Skonto-Angabe in den Zahlungsbedingungen (BT-20) hat das falsche Format

Skonto wird in XRechnung maschinenlesbar in den Zahlungsbedingungen (BT-20) angegeben, in einem genau festgelegten Format. Jede Zeile beginnt mit `#`, die Teile sind mit `#` getrennt und die Zeile endet mit `#` und einem Zeilenumbruch:

```text
#SKONTO#TAGE=14#PROZENT=2.00#
```

Der Prozentsatz hat genau zwei Nachkommastellen mit Punkt. Bezieht sich das Skonto nicht auf den ganzen Zahlbetrag, folgt `#BASISBETRAG=…#` mit zwei Nachkommastellen. Alles in Großbuchstaben, ohne zusätzliche Leerzeichen. Sobald eine Zeile mit `#` beginnt, wird sie gegen dieses Format geprüft.
---
- Die Skontozeile genau im Format schreiben, z.&nbsp;B. `#SKONTO#TAGE=10#PROZENT=3.00#`.
- Mehrere Skontostufen in mehreren Zeilen, jede mit `#` am Ende und Zeilenumbruch danach.
- Freitext wie „Zahlbar innerhalb von 30 Tagen“ in einer eigenen Zeile, die nicht mit `#` beginnt.
- Häufige Fehler: `PROZENT=2` statt `PROZENT=2.00`, Komma statt Punkt, fehlendes `#` am Zeilenende, Leerzeichen.

```text
Zahlbar innerhalb von 30 Tagen ohne Abzug.
#SKONTO#TAGE=10#PROZENT=2.00#
```

# BR-DE-19
IBAN des Zahlungsempfängers (BT-84) ungültig

Bei Zahlungsart `58` (SEPA-Überweisung) soll in BT-84 eine gültige IBAN stehen. Geprüft wird die Prüfsumme der IBAN. Das ist eine Warnung: Die Rechnung wird nicht abgelehnt, die Zahlung könnte aber scheitern.
---
- Die IBAN in den Stammdaten prüfen, ohne Leerzeichen schreiben, z.&nbsp;B. `DE02120300000000202051`.
- Ist es keine SEPA-Bankverbindung, statt `58` den Code `30` (Überweisung) verwenden.

# BR-DE-20
IBAN des Zahlers bei Lastschrift (BT-91) ungültig

Bei Zahlungsart `59` (SEPA-Lastschrift) soll in BT-91 die gültige IBAN des Kontos stehen, von dem abgebucht wird. Geprüft wird die Prüfsumme. Das ist eine Warnung.
---
- Die IBAN des Käufers aus dem Lastschriftmandat übernehmen, ohne Leerzeichen.
- UBL: `cac:PaymentMeans/cac:PaymentMandate/cac:PayerFinancialAccount/cbc:ID`. CII: `ram:PayerPartyDebtorFinancialAccount/ram:IBANID`.

# BR-DE-21
Spezifikationskennung (BT-24) ist nicht die von XRechnung

Die Spezifikationskennung (BT-24) sagt, nach welcher Spezifikation die Rechnung erstellt ist. Für XRechnung 3.0 soll sie lauten:

```text
urn:cen.eu:en16931:2017#compliant#urn:xeinkauf.de:kosit:xrechnung_3.0
```

Für die XRechnung-Extension: `urn:cen.eu:en16931:2017#conformant#urn:xeinkauf.de:kosit:extension:xrechnung_3.0`. Steht dort ein anderer Wert, wird die Rechnung evtl. gar nicht als XRechnung erkannt.
---
- Die Kennung exakt übernehmen, ohne Leerzeichen.
- UBL: `cbc:CustomizationID`. CII: `rsm:ExchangedDocumentContext/ram:GuidelineSpecifiedDocumentContextParameter/ram:ID`.
- Ältere Kennungen wie `xrechnung_2.3` auf `xrechnung_3.0` umstellen.

# BR-DE-22
Dateinamen der Anhänge sind nicht eindeutig

Jeder eingebettete Anhang (BT-125) hat einen Dateinamen (Attribut `filename`). Bei XRechnung müssen alle Dateinamen in der Rechnung verschieden sein, damit der Empfänger die Anhänge eindeutig speichern kann.
---
- Anhängen eindeutige Namen geben, z.&nbsp;B. `lieferschein-4711.pdf` und `stundenzettel-4711.pdf` statt zweimal `anhang.pdf`.

# BR-DE-23-a
Überweisung ohne Kontoangaben (BG-17)

Ist als Zahlungsart eine Überweisung angegeben (BT-81 = `30` oder `58`), muss die Gruppe „Credit transfer“ (BG-17) mit der Bankverbindung des Zahlungsempfängers vorhanden sein, mindestens mit der IBAN bzw. Kontonummer (BT-84).
---
- Die Bankverbindung (IBAN, optional BIC und Kontoinhaber) mitgeben.
- UBL: `cac:PaymentMeans/cac:PayeeFinancialAccount/cbc:ID`. CII: `ram:SpecifiedTradeSettlementPaymentMeans/ram:PayeePartyCreditorFinancialAccount/ram:IBANID`.

# BR-DE-23-b
Überweisung mit Karten- oder Lastschriftangaben

Ist als Zahlungsart eine Überweisung angegeben (BT-81 = `30` oder `58`), dürfen keine Kartenangaben (BG-18) und keine Lastschriftangaben (BG-19) in der Rechnung stehen. Jede Zahlungsart hat ihre eigene Gruppe.
---
- Kartendaten und Mandatsangaben aus der Rechnung entfernen, oder die passende Zahlungsart wählen.
- Sollen mehrere Zahlungswege angeboten werden, ist das in XRechnung nur eingeschränkt möglich; im Zweifel den bevorzugten Weg angeben.

# BR-DE-24-a
Kartenzahlung ohne Kartenangaben (BG-18)

Ist als Zahlungsart eine Kartenzahlung angegeben (BT-81 = `48`, `54` oder `55`), muss genau eine Gruppe „Payment card information“ (BG-18) vorhanden sein, mit der (gekürzten) Kartennummer (BT-87).
---
- Die Kartenangaben ergänzen: nur die ersten sechs und letzten vier Ziffern der Kartennummer (siehe BR-51), optional den Karteninhaber.
- UBL: `cac:PaymentMeans/cac:CardAccount`. CII: `ram:ApplicableTradeSettlementFinancialCard`.

# BR-DE-24-b
Kartenzahlung mit Überweisungs- oder Lastschriftangaben

Ist als Zahlungsart eine Kartenzahlung angegeben (BT-81 = `48`, `54` oder `55`), dürfen keine Überweisungsangaben (BG-17) und keine Lastschriftangaben (BG-19) in der Rechnung stehen.
---
- Bankverbindung und Mandatsangaben entfernen oder die Zahlungsart korrigieren.

# BR-DE-25-a
Lastschrift ohne Lastschriftangaben (BG-19)

Ist als Zahlungsart eine SEPA-Lastschrift angegeben (BT-81 = `59`), muss genau eine Gruppe „Direct debit“ (BG-19) vorhanden sein: Mandatsreferenz (BT-89), Gläubiger-ID (BT-90, BR-DE-30) und IBAN des Zahlers (BT-91, BR-DE-31).
---
- Mandatsreferenz, Gläubiger-Identifikationsnummer und die IBAN des Kunden in die Rechnung schreiben.
- UBL: `cac:PaymentMeans/cac:PaymentMandate`. CII: `ram:SpecifiedTradePaymentTerms/ram:DirectDebitMandateID`, `ram:CreditorReferenceID` und `ram:PayerPartyDebtorFinancialAccount`.

# BR-DE-25-b
Lastschrift mit Überweisungs- oder Kartenangaben

Ist als Zahlungsart eine SEPA-Lastschrift angegeben (BT-81 = `59`), dürfen keine Überweisungsangaben (BG-17) und keine Kartenangaben (BG-18) in der Rechnung stehen.
---
- Die eigene Bankverbindung (BT-84) und Kartendaten aus der Rechnung entfernen. Häufig druckt die Software die Bankverbindung des Verkäufers immer mit; bei Lastschrift muss sie weg.

# BR-DE-26
Korrigierte Rechnung ohne Bezug auf die ursprüngliche Rechnung

Hat die Rechnung den Typ `384` (korrigierte Rechnung), soll sie mindestens eine Referenz auf die vorherige Rechnung enthalten (BG-3 mit der Rechnungsnummer in BT-25 und möglichst dem Datum in BT-26). Das ist eine Warnung.
---
- Nummer und Datum der korrigierten Rechnung angeben.
- UBL: `cac:BillingReference/cac:InvoiceDocumentReference/cbc:ID`. CII: `ram:ApplicableHeaderTradeSettlement/ram:InvoiceReferencedDocument/ram:IssuerAssignedID`.

# BR-DE-27
Telefonnummer des Verkäufers (BT-42) enthält zu wenige Ziffern

Die Telefonnummer im Kontakt des Verkäufers soll mindestens drei Ziffern enthalten. Platzhalter wie `-` oder `n/a` werden mit einer Warnung gemeldet.
---
- Eine echte Telefonnummer hinterlegen, z.&nbsp;B. `+49 211 123456`.

# BR-DE-28
E-Mail-Adresse des Verkäufers (BT-43) hat ein ungültiges Format

Die E-Mail-Adresse im Kontakt des Verkäufers soll genau ein `@` enthalten, ohne Leerzeichen, und nach dem `@` eine Domain mit Punkt. Das ist eine Warnung.
---
- Die Adresse prüfen: keine Leerzeichen, kein `mailto:`, keine zwei Adressen in einem Feld.
- Mehrere Adressen gehen nicht; eine Sammeladresse wie `rechnung@firma.de` verwenden.

# BR-DE-30
Gläubiger-ID (BT-90) bei Lastschrift fehlt

Enthält die Rechnung Lastschriftangaben (BG-19), muss die Gläubiger-Identifikationsnummer des Verkäufers (BT-90) angegeben sein, z.&nbsp;B. `DE98ZZZ09999999999`.
---
- Die Gläubiger-ID aus den Bankstammdaten in die Rechnung übernehmen.
- UBL: `cac:AccountingSupplierParty/cac:Party/cac:PartyIdentification/cbc:ID` mit `schemeID="SEPA"` (oder beim Zahlungsempfänger `cac:PayeeParty`). CII: `ram:ApplicableHeaderTradeSettlement/ram:CreditorReferenceID`.

# BR-DE-31
IBAN des Zahlers (BT-91) bei Lastschrift fehlt

Enthält die Rechnung Lastschriftangaben (BG-19), muss die IBAN des Kontos angegeben sein, von dem abgebucht wird (BT-91).
---
- Die IBAN aus dem SEPA-Mandat des Kunden übernehmen.
- UBL: `cac:PaymentMeans/cac:PaymentMandate/cac:PayerFinancialAccount/cbc:ID`. CII: `ram:SpecifiedTradeSettlementPaymentMeans/ram:PayerPartyDebtorFinancialAccount/ram:IBANID`.

# BR-DE-TMP-32
Liefer- oder Leistungsdatum fehlt

Eine Rechnung sollte angeben, wann geliefert oder geleistet wurde: mit dem Lieferdatum (BT-72), einem Abrechnungszeitraum (BG-14) oder einem Zeitraum in jeder Rechnungsposition (BG-26). Das Leistungsdatum ist auch eine Pflichtangabe nach § 14 UStG. Die KoSIT meldet das derzeit nur als Hinweis.
---
- Das Lieferdatum angeben, bei Dauerleistungen den Leistungszeitraum mit Beginn und Ende.
- UBL: `cac:Delivery/cbc:ActualDeliveryDate` oder `cac:InvoicePeriod`. CII: `ram:ApplicableHeaderTradeDelivery/ram:ActualDeliverySupplyChainEvent/ram:OccurrenceDateTime` oder `ram:BillingSpecifiedPeriod`.

# BR-DE-CVD-01
Vertragsreferenz (BT-12) fehlt bei CVD-Rechnung

Rechnungen nach dem XRechnung-Szenario CVD (Clean Vehicles Directive, in Deutschland das Saubere-Fahrzeuge-Beschaffungs-Gesetz) dienen dem Nachweis der Beschaffung sauberer Fahrzeuge. Dafür muss die Vertragsreferenz (BT-12) angegeben sein.
---
- Die Vertragsnummer des Auftraggebers in BT-12 eintragen.
- UBL: `cac:ContractDocumentReference/cbc:ID`. CII: `ram:ContractReferencedDocument/ram:IssuerAssignedID`.

# BR-DE-CVD-02
Vergabe- oder Losreferenz (BT-17) fehlt bei CVD-Rechnung

Eine Rechnung nach dem XRechnung-Szenario CVD muss die Referenz der Ausschreibung bzw. des Loses (BT-17) enthalten.
---
- Die Vergabenummer bzw. das Los eintragen.
- UBL: `cac:OriginatorDocumentReference/cbc:ID`. CII: `ram:AdditionalReferencedDocument` mit `ram:TypeCode` `50`.

# BR-DE-CVD-03
Keine Rechnungsposition mit Fahrzeugangaben (CVD)

Eine Rechnung nach dem XRechnung-Szenario CVD muss mindestens eine Position enthalten, die das Fahrzeug klassifiziert: eine Artikelklassifizierung (BT-158) mit dem Schema `CVD` und ein Artikelmerkmal (BT-160) mit dem Namen `cva`.
---
- In der Position des Fahrzeugs die Fahrzeugklasse als Klassifizierung mit Schema `CVD` angeben (`M1`, `M2`, `M3`, `N1`, `N2` oder `N3`, siehe BR-DE-CVD-04).
- Zusätzlich ein Artikelmerkmal mit Name `cva` und Wert `clean`, `zero-emission` oder `other` (BR-DE-CVD-05).

# BR-DE-CVD-04
Ungültige Fahrzeugklasse (CVD)

Eine Artikelklassifizierung (BT-158) mit dem Schema `CVD` muss eine der Fahrzeugklassen `M1`, `M2`, `M3`, `N1`, `N2` oder `N3` enthalten.
---
- Die Fahrzeugklasse nach EU-Typgenehmigung angeben, z.&nbsp;B. `M1` für Pkw oder `N1` für leichte Nutzfahrzeuge.

# BR-DE-CVD-05
Ungültiger Wert im Artikelmerkmal cva (CVD)

Hat ein Artikelmerkmal (BT-160) den Namen `cva`, muss sein Wert (BT-161) `clean`, `zero-emission` oder `other` sein.
---
- Den Wert genau so schreiben, klein und mit Bindestrich: `clean`, `zero-emission` oder `other`.

# BR-DE-CVD-06-a
Fahrzeugklasse ohne Merkmal cva (CVD)

Enthält eine Rechnungsposition eine Klassifizierung mit Schema `CVD`, muss dieselbe Position genau ein Artikelmerkmal mit Name `cva` haben.
---
- In der Position das Merkmal `cva` mit `clean`, `zero-emission` oder `other` ergänzen.

# BR-DE-CVD-06-b
Merkmal cva ohne Fahrzeugklasse (CVD)

Enthält eine Rechnungsposition das Artikelmerkmal `cva`, muss dieselbe Position genau eine Klassifizierung (BT-158) mit Schema `CVD` haben.
---
- In der Position die Fahrzeugklasse (`M1` bis `N3`) als Klassifizierung mit Schema `CVD` ergänzen.

# BR-TMP-CVD-01
Unbekanntes Schema der Artikelklassifizierung (BT-158)

Das Schema einer Artikelklassifizierung (BT-158, Attribut `listID`) muss aus der Codeliste UNTDID 7143 stammen, z.&nbsp;B. `STI`, `HS` oder `CVD`.
---
- Ein gültiges Schema angeben. Für Fahrzeugklassen im CVD-Szenario `CVD`.

# BR-TMP-2
Externer Dokumentenverweis (BT-124) ist keine gültige URL

Der Verweis auf ein externes Dokument (BT-124) muss eine absolute URL sein, also mit Schema wie `https://` beginnen.
---
- Die vollständige Adresse angeben, z.&nbsp;B. `https://example.com/lieferschein/4711.pdf` statt `www.example.com/…` oder eines Dateipfads.

# BR-TMP-3
Basismenge oder Einheit im Brutto- und Nettopreis verschieden (CII)

Steht die Basismenge des Preises (BT-149) sowohl beim Bruttopreis als auch beim Nettopreis, müssen beide Werte gleich sein. Steht die Einheit (BT-150) beim Nettopreis, muss sie auch beim Bruttopreis stehen, mit demselben Wert. Sonst ist nicht klar, worauf sich der Preis bezieht.
---
- `ram:BasisQuantity` in `ram:GrossPriceProductTradePrice` und `ram:NetPriceProductTradePrice` mit derselben Menge und demselben `unitCode` schreiben, oder nur beim Nettopreis.

# BR-TMP-4
Mehrere Beschreibungen in einem Zusatzdokument (CII)

Ein Zusatzdokument (BG-24) darf in CII höchstens eine Beschreibung (BT-123, `ram:Name`) haben. Das ist eine Warnung.
---
- Die Beschreibungen zu einem Text zusammenfassen oder auf mehrere Zusatzdokumente verteilen.

# BR-TMP-5
Mehrere Anhänge in einem Zusatzdokument (CII)

Ein Zusatzdokument (BG-24) darf in CII höchstens einen eingebetteten Anhang (BT-125, `ram:AttachmentBinaryObject`) haben. Das ist eine Warnung.
---
- Für jeden Anhang ein eigenes `ram:AdditionalReferencedDocument` anlegen.

# BR-TMP-6
Datum nicht im Format JJJJ-MM-TT (UBL)

In UBL müssen Datumsangaben im Format `JJJJ-MM-TT` stehen, z.&nbsp;B. `2026-12-06`, ohne Uhrzeit und ohne Zeitzone. Das ist eine Warnung.
---
- Datumswerte ohne Zeitanteil schreiben: `2026-12-06` statt `2026-12-06T00:00:00` oder `06.12.2026`.

# BR-TMP-7
Datum nicht im Format 102 (CII)

In CII stehen Datumsangaben in `udt:DateTimeString` mit dem Attribut `format="102"` und dem Wert `JJJJMMTT`, z.&nbsp;B. `20261206`. Das ist eine Warnung.
---
- So schreiben: `<udt:DateTimeString format="102">20261206</udt:DateTimeString>`.

# BR-DEX-01
Unzulässiger Dateityp im Anhang (XRechnung-Extension)

Eingebettete Anhänge (BT-125) dürfen in der XRechnung-Extension nur diese MIME-Typen haben: `application/pdf`, `image/png`, `image/jpeg`, `text/csv`, `application/vnd.openxmlformats-officedocument.spreadsheetml.sheet` (Excel), `application/vnd.oasis.opendocument.spreadsheet` (ODS) und zusätzlich `application/xml`.
---
- Den Anhang in eines der Formate umwandeln, z.&nbsp;B. Word-Dokumente in PDF.
- Den MIME-Typ im Attribut `mimeCode` passend zum Inhalt setzen.

# BR-DEX-02
Summe der Unterpositionen stimmt nicht (XRechnung-Extension, UBL)

In der XRechnung-Extension können Positionen Unterpositionen haben (BG-DEX-01). Der Nettobetrag einer Position (BT-131) soll der Summe der Nettobeträge ihrer direkten Unterpositionen entsprechen. Das ist eine Warnung.
---
- Die Nettobeträge der Unterpositionen gerundet aufsummieren und als Betrag der übergeordneten Position schreiben.

# BR-DEX-03
Unterposition ohne Steuerangabe (XRechnung-Extension, UBL)

Jede Unterposition (BG-DEX-01) muss genau eine Steuerangabe (BG-DEX-06) enthalten, also Steuerkategorie und Steuersatz.
---
- In jeder `cac:SubInvoiceLine` unter `cac:Item` genau eine `cac:ClassifiedTaxCategory` angeben.

# BR-DEX-04
Unbekanntes Schema einer Kennung (XRechnung-Extension)

Das Schema einer Kennung von Verkäufer, Käufer oder Zahlungsempfänger (BT-29, BT-46, BT-60, Attribut `schemeID`) muss aus der ISO-6523-ICD-Liste stammen (in der Extension erweitert, u.&nbsp;a. für DiGA). Beim Verkäufer und Zahlungsempfänger ist außerdem `SEPA` für die Gläubiger-ID erlaubt.
---
- Ein gültiges Schema angeben, z.&nbsp;B. `0088` für GLN, oder die Kennung ohne `schemeID` schreiben.

# BR-DEX-05
Unbekanntes Schema einer Registernummer (XRechnung-Extension)

Das Schema der Registernummer von Verkäufer, Käufer oder Zahlungsempfänger (BT-30, BT-47, BT-61) muss aus der ISO-6523-ICD-Liste stammen, in der Extension erweitert.
---
- Ein gültiges ICD-Schema angeben oder `schemeID` weglassen.

# BR-DEX-06
Unbekanntes Schema der Artikelkennung (XRechnung-Extension)

Das Schema der standardisierten Artikelkennung (BT-157, z.&nbsp;B. GTIN) muss aus der ISO-6523-ICD-Liste stammen, in der Extension erweitert. Für GTIN ist das `0160`.
---
- Für GTIN/EAN `schemeID="0160"` verwenden.

# BR-DEX-07
Unbekanntes Schema der elektronischen Adresse (XRechnung-Extension)

Das Schema der elektronischen Adresse von Verkäufer oder Käufer (BT-34, BT-49) muss aus der EAS-Codeliste stammen, in der Extension erweitert. Für E-Mail-Adressen ist das `EM`, für die Leitweg-ID `0204`.
---
- Ein gültiges EAS-Schema setzen, z.&nbsp;B. `schemeID="EM"` bei einer E-Mail-Adresse.

# BR-DEX-08
Unbekanntes Schema der Lieferortkennung (XRechnung-Extension)

Das Schema der Kennung des Lieferorts (BT-71) muss aus der ISO-6523-ICD-Liste stammen, in der Extension erweitert.
---
- Ein gültiges Schema angeben, z.&nbsp;B. `0088` für eine GLN, oder `schemeID` weglassen.

# BR-DEX-09
Zahlbetrag mit Zahlungen Dritter stimmt nicht (XRechnung-Extension, UBL)

In der XRechnung-Extension kann ein Teil der Rechnung von Dritten bezahlt werden (BG-DEX-09). Dann gilt: Zahlbetrag (BT-115) = Rechnungsbetrag brutto (BT-112) minus bereits gezahlt (BT-113) plus Rundung (BT-114) plus Summe der Zahlungen Dritter (BT-DEX-002).
---
- Den Zahlbetrag nach dieser Formel berechnen. Die Beträge der Zahlungen Dritter haben das Vorzeichen, mit dem sie in die Formel eingehen.

# BR-DEX-10
Art der Zahlung Dritter (BT-DEX-001) fehlt

Enthält die Rechnung eine Zahlung Dritter (BG-DEX-09), muss deren Art angegeben sein (BT-DEX-001).
---
- In `cac:PrepaidPayment` die Art der Zahlung in `cbc:ID` angeben.

# BR-DEX-11
Betrag der Zahlung Dritter (BT-DEX-002) fehlt

Enthält die Rechnung eine Zahlung Dritter (BG-DEX-09), muss deren Betrag angegeben sein (BT-DEX-002).
---
- Den Betrag in `cac:PrepaidPayment/cbc:PaidAmount` angeben.

# BR-DEX-12
Beschreibung der Zahlung Dritter (BT-DEX-003) fehlt

Enthält die Rechnung eine Zahlung Dritter (BG-DEX-09), muss sie beschrieben sein (BT-DEX-003).
---
- Eine kurze Beschreibung in `cac:PrepaidPayment/cbc:InstructionID` ergänzen, z.&nbsp;B. wer zahlt und warum.

# BR-DEX-13
Zu viele Nachkommastellen bei Zahlung Dritter (BT-DEX-002)

Der Betrag einer Zahlung Dritter darf höchstens zwei Nachkommastellen haben.
---
- Den Betrag auf zwei Nachkommastellen runden.

# BR-DEX-14
Falsche Währung bei Zahlung Dritter (BT-DEX-002)

Der Betrag einer Zahlung Dritter muss in der Rechnungswährung (BT-5) angegeben sein.
---
- Das Attribut `currencyID` des Betrags auf die Rechnungswährung setzen, z.&nbsp;B. `EUR`.

# BR-DEX-15
Unterpositionen in CII werden von XRechnung nicht unterstützt

Die CII-Rechnung sieht so aus, als würde sie Unterpositionen verwenden (Positionen mit übergeordneter Position). XRechnung unterstützt Unterpositionen nur in UBL (Extension). Das ist eine Warnung.
---
- Die Positionen flach übermitteln, ohne `ram:ParentLineID`.
- Werden Unterpositionen gebraucht, die XRechnung-Extension in UBL verwenden.
