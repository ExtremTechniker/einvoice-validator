# PEPPOL-EN16931-R001
Prozesskennung (BT-23) fehlt

Eine XRechnung muss die Geschäftsprozesskennung (BT-23) enthalten. Sie sagt, in welchem Ablauf die Rechnung ausgetauscht wird. Üblich ist der PEPPOL-Prozess für Rechnungen:

```text
urn:fdc:peppol.eu:2017:poacc:billing:01:1.0
```
---
- Die Kennung oben eintragen, sofern mit dem Empfänger nichts anderes vereinbart ist.
- UBL: `cbc:ProfileID`. CII: `rsm:ExchangedDocumentContext/ram:BusinessProcessSpecifiedDocumentContextParameter/ram:ID`.

# PEPPOL-EN16931-R005
Steuerwährung (BT-6) gleich Rechnungswährung

Die Währung für die Umsatzsteuer (BT-6) ist nur für Rechnungen gedacht, deren Rechnungswährung (BT-5) nicht die Landeswährung ist, z.&nbsp;B. eine Rechnung in USD, deren Steuer in EUR ausgewiesen werden muss. Ist BT-6 gleich BT-5, ist die Angabe überflüssig und unzulässig.
---
- BT-6 weglassen, wenn die Rechnung in Euro gestellt ist.
- UBL: `cbc:TaxCurrencyCode`. CII: `ram:ApplicableHeaderTradeSettlement/ram:TaxCurrencyCode`.

# PEPPOL-EN16931-R008
Leere Elemente in der Rechnung

Die Rechnung enthält ein Element ohne Inhalt, z.&nbsp;B. `<cbc:Note/>` oder `<ram:Name></ram:Name>`. Leere Elemente sind nicht erlaubt: Ein Feld ist entweder befüllt oder fehlt ganz. In XRechnung ist das ein Fehler, in ZUGFeRD eine Warnung.

Häufige Ursache: Die Software schreibt alle Felder einer Vorlage, auch wenn in den Stammdaten nichts hinterlegt ist. Ausnahme in CII: Das leere `ram:ApplicableHeaderTradeDelivery` ist erlaubt, weil das Element dort Pflicht ist.
---
- Im Prüfbericht die Fundstelle ansehen und das leere Element weglassen.
- Im Export Felder nur schreiben, wenn sie einen Wert haben. Auch Elemente, die nur Leerzeichen enthalten, gelten als leer.

# PEPPOL-EN16931-R010
Elektronische Adresse des Käufers (BT-49) fehlt

Jede XRechnung braucht eine elektronische Adresse des Käufers (BT-49) mit Schema (`schemeID`). Bei öffentlichen Auftraggebern ist das in der Regel die Leitweg-ID mit Schema `0204`, sonst oft eine E-Mail-Adresse mit Schema `EM`.
---
- Die Adresse mit Schema angeben.
- UBL: `cac:AccountingCustomerParty/cac:Party/cbc:EndpointID schemeID="0204"`. CII: `ram:BuyerTradeParty/ram:URIUniversalCommunication/ram:URIID schemeID="0204"`.

```xml
<!-- UBL -->
<cbc:EndpointID schemeID="0204">04011000-12345-67</cbc:EndpointID>
```

# PEPPOL-EN16931-R020
Elektronische Adresse des Verkäufers (BT-34) fehlt

Jede XRechnung braucht eine elektronische Adresse des Verkäufers (BT-34) mit Schema (`schemeID`), z.&nbsp;B. eine E-Mail-Adresse mit Schema `EM`.
---
- Die Adresse mit Schema angeben, z.&nbsp;B. `rechnung@firma.de` mit `schemeID="EM"`.
- UBL: `cac:AccountingSupplierParty/cac:Party/cbc:EndpointID`. CII: `ram:SellerTradeParty/ram:URIUniversalCommunication/ram:URIID`.

# PEPPOL-EN16931-R040
Betrag des Nachlasses oder Zuschlags passt nicht zu Prozentsatz und Basis

Sind bei einem Nachlass oder Zuschlag Basisbetrag und Prozentsatz angegeben, muss der Betrag genau Basisbetrag × Prozentsatz / 100 sein, gerundet auf zwei Nachkommastellen.

Beispiel: Basis 250,00, 3 % → Betrag 7,50.
---
- Den Betrag aus Basis und Prozentsatz berechnen und auf zwei Nachkommastellen runden.
- Ist der Betrag fest vorgegeben (z.&nbsp;B. ein Pauschalrabatt), Basis und Prozentsatz weglassen.

# PEPPOL-EN16931-R041
Basisbetrag fehlt beim Nachlass oder Zuschlag

Ist bei einem Nachlass oder Zuschlag ein Prozentsatz angegeben, muss auch der Basisbetrag angegeben sein, auf den sich der Prozentsatz bezieht.
---
- Den Basisbetrag ergänzen (UBL `cbc:BaseAmount`, CII `ram:BasisAmount`) oder den Prozentsatz weglassen.

# PEPPOL-EN16931-R042
Prozentsatz fehlt beim Nachlass oder Zuschlag

Ist bei einem Nachlass oder Zuschlag ein Basisbetrag angegeben, muss auch der Prozentsatz angegeben sein.
---
- Den Prozentsatz ergänzen (UBL `cbc:MultiplierFactorNumeric`, CII `ram:CalculationPercent`) oder den Basisbetrag weglassen.

# PEPPOL-EN16931-R043
Kennzeichen Nachlass/Zuschlag muss true oder false sein (UBL)

Ob ein Nachlass oder ein Zuschlag gemeint ist, sagt `cbc:ChargeIndicator`: `false` für Nachlass, `true` für Zuschlag. Andere Schreibweisen wie `0`, `1`, `TRUE` oder `False` sind nicht erlaubt.
---
- Genau `true` oder `false` in Kleinbuchstaben schreiben.

# PEPPOL-EN16931-R043-1
Kennzeichen Nachlass/Zuschlag muss true oder false sein (CII, Dokumentebene)

Ob ein Nachlass oder ein Zuschlag gemeint ist, sagt in CII `ram:ChargeIndicator/udt:Indicator`: `false` für Nachlass, `true` für Zuschlag. Andere Werte sind nicht erlaubt.
---
- In `ram:SpecifiedTradeAllowanceCharge` genau `<ram:ChargeIndicator><udt:Indicator>false</udt:Indicator></ram:ChargeIndicator>` bzw. `true` schreiben.

# PEPPOL-EN16931-R043-2
Kennzeichen Nachlass/Zuschlag muss true oder false sein (CII, Position)

Ob ein Nachlass oder Zuschlag in einer Rechnungsposition gemeint ist, sagt `ram:ChargeIndicator/udt:Indicator`: `false` oder `true`. Andere Werte sind nicht erlaubt.
---
- In der Position genau `false` (Nachlass) oder `true` (Zuschlag) schreiben.

# PEPPOL-EN16931-R044
Zuschlag auf Preisebene nicht erlaubt

Auf der Ebene des Artikelpreises (BT-147) ist nur ein Nachlass erlaubt, also der Unterschied zwischen Brutto- und Nettopreis. Ein Zuschlag auf den Preis (`ChargeIndicator` = `true`) ist nicht vorgesehen.
---
- Zuschläge als Positionszuschlag (BG-28) oder direkt im Nettopreis abbilden.
- Beim Preis `ChargeIndicator` auf `false` setzen.

# PEPPOL-EN16931-R046
Nettopreis passt nicht zu Bruttopreis und Rabatt

Ist ein Bruttopreis (BT-148) angegeben, muss der Nettopreis (BT-146) genau Bruttopreis minus Preisnachlass (BT-147) sein.
---
- Den Nettopreis aus Bruttopreis und Nachlass berechnen, mit gleicher Genauigkeit.
- Prüfen, ob der Nachlass als Betrag je Einheit angegeben ist und nicht als Prozentsatz.

# PEPPOL-EN16931-R053
Mehr als ein Steuergesamtbetrag in Rechnungswährung

Der Gesamtbetrag der Umsatzsteuer darf in der Rechnungswährung nur einmal vorkommen. Ein zweiter Betrag ist nur in der Steuerwährung (BT-6) erlaubt.
---
- In UBL nur ein `cac:TaxTotal` mit Aufschlüsselung in Rechnungswährung schreiben. In CII nur ein `ram:TaxTotalAmount` mit `currencyID` der Rechnungswährung.

# PEPPOL-EN16931-R054
Mehr als ein Steuergesamtbetrag in Steuerwährung

Ist eine Steuerwährung (BT-6) angegeben, darf der Steuerbetrag in dieser Währung (BT-111) nur einmal vorkommen.
---
- Den Steuerbetrag in Steuerwährung nur einmal angeben, ohne Aufschlüsselung.

# PEPPOL-EN16931-R055
Steuerbeträge in Rechnungs- und Steuerwährung haben verschiedene Vorzeichen

Der Steuerbetrag in Rechnungswährung (BT-110) und der in Steuerwährung (BT-111) müssen dasselbe Vorzeichen haben. Ein Betrag kann nicht positiv und der andere negativ sein.
---
- Beide Beträge mit demselben Wechselkurs und Vorzeichen berechnen.

# PEPPOL-EN16931-R061
Mandatsreferenz (BT-89) bei Lastschrift fehlt

Ist als Zahlungsart eine Lastschrift angegeben, muss die Referenz des Lastschriftmandats (BT-89) angegeben sein.
---
- Die Mandatsreferenz des Kunden eintragen.
- UBL: `cac:PaymentMeans/cac:PaymentMandate/cbc:ID`. CII: `ram:SpecifiedTradePaymentTerms/ram:DirectDebitMandateID`.

# PEPPOL-EN16931-R101
Dokumentverweis in einer Position nur als Objektkennung erlaubt

In einer Rechnungsposition darf ein Verweis auf ein zusätzliches Dokument nur die Objektkennung der Position sein (BT-128, Dokumenttyp `130`), z.&nbsp;B. eine Zählernummer oder ein Abonnement. Andere Dokumente wie Lieferscheine, Stundenzettel oder Anhänge gehören auf Dokumentebene in die Zusatzdokumente (BG-24).
---
- Verweise auf Lieferscheine, Anhänge usw. aus der Position nehmen und als `cac:AdditionalDocumentReference` (UBL) bzw. `ram:AdditionalReferencedDocument` in `ram:ApplicableHeaderTradeAgreement` (CII) auf Dokumentebene angeben.
- Ist eine Objektkennung gemeint, in der Position den Dokumenttyp `130` setzen.

# PEPPOL-EN16931-R110
Beginn des Positionszeitraums liegt außerhalb des Rechnungszeitraums

Haben Rechnung und Position je einen Zeitraum, muss der Beginn des Positionszeitraums (BT-134) innerhalb des Rechnungszeitraums (BT-73 bis BT-74) liegen.
---
- Den Rechnungszeitraum so wählen, dass er alle Positionszeiträume umfasst, oder ihn weglassen.

# PEPPOL-EN16931-R111
Ende des Positionszeitraums liegt außerhalb des Rechnungszeitraums

Haben Rechnung und Position je einen Zeitraum, muss das Ende des Positionszeitraums (BT-135) innerhalb des Rechnungszeitraums liegen.
---
- Den Rechnungszeitraum so wählen, dass er alle Positionszeiträume umfasst, oder ihn weglassen.

# PEPPOL-EN16931-R120
Nettobetrag der Position passt nicht zu Menge und Preis

Der Nettobetrag einer Position (BT-131) soll gleich Menge (BT-129) × Nettopreis (BT-146) / Basismenge (BT-149) plus Zuschläge minus Nachlässe der Position sein, auf zwei Nachkommastellen gerundet. Das ist eine Warnung.

Beispiel: 3 Stück à 19,99 = 59,97. Steht ein Preis je 100 Stück, muss die Basismenge `100` angegeben sein.
---
- Den Positionsbetrag aus Menge und Preis berechnen und erst am Ende runden.
- Rabatte in der Position als Positionsnachlass (BG-27) angeben oder im Nettopreis, aber nicht stillschweigend im Betrag.
- Bei Preisen je Mengeneinheit (z.&nbsp;B. je 1000 Stück) die Basismenge angeben.

# PEPPOL-EN16931-R121
Basismenge des Preises (BT-149) muss größer als 0 sein

Die Basismenge des Preises (BT-149), auf die sich der Preis bezieht, muss eine positive Zahl sein.
---
- `1` angeben oder die Basismenge weglassen (dann gilt 1).

# PEPPOL-EN16931-R130
Einheit der Basismenge passt nicht zur Mengeneinheit

Die Einheit der Basismenge des Preises (BT-150) muss dieselbe sein wie die Einheit der berechneten Menge (BT-130). Sonst ist nicht klar, wie Menge und Preis zusammenpassen.
---
- Bei Menge und Basismenge denselben `unitCode` verwenden, z.&nbsp;B. beide `H87` (Stück) oder beide `HUR` (Stunde).
