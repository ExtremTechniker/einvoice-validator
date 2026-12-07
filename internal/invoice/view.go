package invoice

import (
	"errors"
	"strings"

	"github.com/ExtremTechniker/einvoice-validator/internal/xmltree"
)

// Data is the content of an invoice as people read it: the business terms
// of EN 16931 (BT/BG numbers in the comments) from either syntax, UBL or
// CII. Values are passed through as written (amounts as decimal strings,
// codes as codes) except dates, which become YYYY-MM-DD. It is for showing
// an invoice, not for checking it: a field the document lacks stays empty.
type Data struct {
	Syntax           string   `json:"syntax"`
	Profile          string   `json:"profile,omitempty"`           // set by the caller (Source.Profile)
	TypeCode         string   `json:"type_code,omitempty"`         // BT-3
	Number           string   `json:"number,omitempty"`            // BT-1
	IssueDate        string   `json:"issue_date,omitempty"`        // BT-2
	DueDate          string   `json:"due_date,omitempty"`          // BT-9
	Currency         string   `json:"currency,omitempty"`          // BT-5
	BuyerReference   string   `json:"buyer_reference,omitempty"`   // BT-10 (Leitweg-ID)
	ProjectReference string   `json:"project_reference,omitempty"` // BT-11
	ContractRef      string   `json:"contract_reference,omitempty"`
	OrderReference   string   `json:"order_reference,omitempty"`   // BT-13
	PrecedingInvoice string   `json:"preceding_invoice,omitempty"` // BT-25
	DeliveryDate     string   `json:"delivery_date,omitempty"`     // BT-72
	PeriodStart      string   `json:"period_start,omitempty"`      // BT-73
	PeriodEnd        string   `json:"period_end,omitempty"`        // BT-74
	Notes            []string `json:"notes,omitempty"`             // BT-22

	Seller Party `json:"seller"` // BG-4
	Buyer  Party `json:"buyer"`  // BG-7

	Payment           Payment           `json:"payment"`
	AllowancesCharges []AllowanceCharge `json:"allowances_charges,omitempty"` // BG-20, BG-21
	Lines             []Line            `json:"lines,omitempty"`              // BG-25
	VAT               []VATBreakdown    `json:"vat,omitempty"`                // BG-23
	Totals            Totals            `json:"totals"`                       // BG-22
	Attachments       []Attachment      `json:"attachments,omitempty"`        // BG-24
}

type Party struct {
	Name              string `json:"name,omitempty"`         // BT-27 / BT-44
	TradingName       string `json:"trading_name,omitempty"` // BT-28 / BT-45
	Street            string `json:"street,omitempty"`
	AdditionalStreet  string `json:"additional_street,omitempty"`
	Postcode          string `json:"postcode,omitempty"`
	City              string `json:"city,omitempty"`
	Country           string `json:"country,omitempty"`
	VATID             string `json:"vat_id,omitempty"`     // BT-31 / BT-48
	TaxNumber         string `json:"tax_number,omitempty"` // BT-32
	ElectronicAddress string `json:"electronic_address,omitempty"`
	ContactName       string `json:"contact_name,omitempty"`
	ContactPhone      string `json:"contact_phone,omitempty"`
	ContactEmail      string `json:"contact_email,omitempty"`
}

type Payment struct {
	MeansCode   string `json:"means_code,omitempty"` // BT-81
	MeansText   string `json:"means_text,omitempty"` // BT-82
	Reference   string `json:"reference,omitempty"`  // BT-83 Verwendungszweck
	IBAN        string `json:"iban,omitempty"`       // BT-84
	AccountName string `json:"account_name,omitempty"`
	BIC         string `json:"bic,omitempty"`   // BT-86
	Terms       string `json:"terms,omitempty"` // BT-20
	MandateID   string `json:"mandate_id,omitempty"`
	DebitedIBAN string `json:"debited_iban,omitempty"` // BT-91
}

type AllowanceCharge struct {
	Charge      bool   `json:"charge"`
	Amount      string `json:"amount,omitempty"`
	BaseAmount  string `json:"base_amount,omitempty"`
	Percent     string `json:"percent,omitempty"`
	Reason      string `json:"reason,omitempty"`
	VATCategory string `json:"vat_category,omitempty"`
	VATRate     string `json:"vat_rate,omitempty"`
}

type Line struct {
	ID          string `json:"id,omitempty"` // BT-126
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
	Note        string `json:"note,omitempty"`
	SellerID    string `json:"seller_id,omitempty"`
	Quantity    string `json:"quantity,omitempty"`  // BT-129
	Unit        string `json:"unit,omitempty"`      // BT-130
	NetPrice    string `json:"net_price,omitempty"` // BT-146
	PriceBase   string `json:"price_base,omitempty"`
	Amount      string `json:"amount,omitempty"` // BT-131
	VATCategory string `json:"vat_category,omitempty"`
	VATRate     string `json:"vat_rate,omitempty"`
	PeriodStart string `json:"period_start,omitempty"`
	PeriodEnd   string `json:"period_end,omitempty"`
}

type VATBreakdown struct {
	Category        string `json:"category,omitempty"` // BT-118
	Rate            string `json:"rate,omitempty"`     // BT-119
	Base            string `json:"base,omitempty"`     // BT-116
	Amount          string `json:"amount,omitempty"`   // BT-117
	ExemptionReason string `json:"exemption_reason,omitempty"`
}

type Totals struct {
	Lines      string `json:"lines,omitempty"`      // BT-106
	Allowances string `json:"allowances,omitempty"` // BT-107
	Charges    string `json:"charges,omitempty"`    // BT-108
	Net        string `json:"net,omitempty"`        // BT-109
	VAT        string `json:"vat,omitempty"`        // BT-110
	Gross      string `json:"gross,omitempty"`      // BT-112
	Prepaid    string `json:"prepaid,omitempty"`    // BT-113
	Rounding   string `json:"rounding,omitempty"`   // BT-114
	Due        string `json:"due,omitempty"`        // BT-115
}

type Attachment struct {
	ID          string `json:"id,omitempty"` // BT-122
	Description string `json:"description,omitempty"`
	Filename    string `json:"filename,omitempty"`
	MimeType    string `json:"mime_type,omitempty"`
	Data        string `json:"data,omitempty"` // base64, as in the document
	URI         string `json:"uri,omitempty"`  // BT-124
}

// ErrNotInvoice: the XML is none of the syntaxes Read understands.
var ErrNotInvoice = errors.New("not a UBL or CII invoice")

// Read extracts the invoice content from invoice XML (UBL Invoice, UBL
// CreditNote or CII). It does not validate.
func Read(doc []byte) (*Data, error) {
	d, err := xmltree.Parse(doc, "")
	if err != nil {
		return nil, err
	}
	root := d.Element()
	if root == nil {
		return nil, ErrNotInvoice
	}
	switch {
	case root.Local == "CrossIndustryInvoice" && strings.HasPrefix(root.Space, "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice"):
		return readCII(root), nil
	case root.Local == "Invoice" && strings.HasPrefix(root.Space, "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"),
		root.Local == "CreditNote" && strings.HasPrefix(root.Space, "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"):
		return readUBL(root), nil
	}
	return nil, ErrNotInvoice
}

// ---------- navigation by local names ----------

// all returns the elements at path (local names separated by '/').
func all(n *xmltree.Node, path string) []*xmltree.Node {
	if n == nil {
		return nil
	}
	cur := []*xmltree.Node{n}
	for _, step := range strings.Split(path, "/") {
		var next []*xmltree.Node
		for _, c := range cur {
			for _, ch := range c.Children {
				if ch.Kind == xmltree.ElementNode && ch.Local == step {
					next = append(next, ch)
				}
			}
		}
		cur = next
	}
	return cur
}

func first(n *xmltree.Node, path string) *xmltree.Node {
	if s := all(n, path); len(s) > 0 {
		return s[0]
	}
	return nil
}

func text(n *xmltree.Node, path string) string {
	if e := first(n, path); e != nil {
		return strings.TrimSpace(e.StringValue())
	}
	return ""
}

func texts(n *xmltree.Node, path string) []string {
	var out []string
	for _, e := range all(n, path) {
		if t := strings.TrimSpace(e.StringValue()); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func attr(n *xmltree.Node, path, name string) string {
	if e := first(n, path); e != nil {
		v, _ := e.Attr(name)
		return v
	}
	return ""
}

// date normalizes CII format 102 (YYYYMMDD) to YYYY-MM-DD; UBL dates
// already have that form.
func date(s string) string {
	if len(s) == 8 && !strings.Contains(s, "-") {
		return s[:4] + "-" + s[4:6] + "-" + s[6:]
	}
	return s
}

// amountIn returns the first amount at path in the given currency, or the
// first one if none states it (tax totals can come twice: invoice and VAT
// accounting currency).
func amountIn(n *xmltree.Node, path, currency string) string {
	els := all(n, path)
	for _, e := range els {
		if c, ok := e.Attr("currencyID"); ok && c == currency {
			return strings.TrimSpace(e.StringValue())
		}
	}
	if len(els) > 0 {
		return strings.TrimSpace(els[0].StringValue())
	}
	return ""
}

// ---------- CII ----------

func readCII(root *xmltree.Node) *Data {
	doc := first(root, "ExchangedDocument")
	tx := first(root, "SupplyChainTradeTransaction")
	agr := first(tx, "ApplicableHeaderTradeAgreement")
	set := first(tx, "ApplicableHeaderTradeSettlement")
	d := &Data{
		Syntax:           "CII",
		Number:           text(doc, "ID"),
		TypeCode:         text(doc, "TypeCode"),
		IssueDate:        date(text(doc, "IssueDateTime/DateTimeString")),
		Notes:            texts(doc, "IncludedNote/Content"),
		BuyerReference:   text(agr, "BuyerReference"),
		OrderReference:   text(agr, "BuyerOrderReferencedDocument/IssuerAssignedID"),
		ContractRef:      text(agr, "ContractReferencedDocument/IssuerAssignedID"),
		ProjectReference: text(agr, "SpecifiedProcuringProject/ID"),
		DeliveryDate:     date(text(tx, "ApplicableHeaderTradeDelivery/ActualDeliverySupplyChainEvent/OccurrenceDateTime/DateTimeString")),
		Currency:         text(set, "InvoiceCurrencyCode"),
		PrecedingInvoice: text(set, "InvoiceReferencedDocument/IssuerAssignedID"),
		PeriodStart:      date(text(set, "BillingSpecifiedPeriod/StartDateTime/DateTimeString")),
		PeriodEnd:        date(text(set, "BillingSpecifiedPeriod/EndDateTime/DateTimeString")),
		DueDate:          date(text(set, "SpecifiedTradePaymentTerms/DueDateDateTime/DateTimeString")),
		Seller:           ciiParty(first(agr, "SellerTradeParty")),
		Buyer:            ciiParty(first(agr, "BuyerTradeParty")),
	}

	pm := first(set, "SpecifiedTradeSettlementPaymentMeans")
	d.Payment = Payment{
		MeansCode:   text(pm, "TypeCode"),
		MeansText:   text(pm, "Information"),
		Reference:   text(set, "PaymentReference"),
		IBAN:        text(pm, "PayeePartyCreditorFinancialAccount/IBANID"),
		AccountName: text(pm, "PayeePartyCreditorFinancialAccount/AccountName"),
		BIC:         text(pm, "PayeeSpecifiedCreditorFinancialInstitution/BICID"),
		Terms:       strings.Join(texts(set, "SpecifiedTradePaymentTerms/Description"), "\n"),
		MandateID:   text(set, "SpecifiedTradePaymentTerms/DirectDebitMandateID"),
		DebitedIBAN: text(pm, "PayerPartyDebtorFinancialAccount/IBANID"),
	}
	if d.Payment.IBAN == "" {
		d.Payment.IBAN = text(pm, "PayeePartyCreditorFinancialAccount/ProprietaryID")
	}

	for _, ac := range all(set, "SpecifiedTradeAllowanceCharge") {
		d.AllowancesCharges = append(d.AllowancesCharges, AllowanceCharge{
			Charge:      text(ac, "ChargeIndicator/Indicator") == "true",
			Amount:      text(ac, "ActualAmount"),
			BaseAmount:  text(ac, "BasisAmount"),
			Percent:     text(ac, "CalculationPercent"),
			Reason:      text(ac, "Reason"),
			VATCategory: text(ac, "CategoryTradeTax/CategoryCode"),
			VATRate:     text(ac, "CategoryTradeTax/RateApplicablePercent"),
		})
	}

	for _, li := range all(tx, "IncludedSupplyChainTradeLineItem") {
		price := first(li, "SpecifiedLineTradeAgreement/NetPriceProductTradePrice")
		ls := first(li, "SpecifiedLineTradeSettlement")
		d.Lines = append(d.Lines, Line{
			ID:          text(li, "AssociatedDocumentLineDocument/LineID"),
			Note:        strings.Join(texts(li, "AssociatedDocumentLineDocument/IncludedNote/Content"), "\n"),
			Name:        text(li, "SpecifiedTradeProduct/Name"),
			Description: text(li, "SpecifiedTradeProduct/Description"),
			SellerID:    text(li, "SpecifiedTradeProduct/SellerAssignedID"),
			Quantity:    text(li, "SpecifiedLineTradeDelivery/BilledQuantity"),
			Unit:        attr(li, "SpecifiedLineTradeDelivery/BilledQuantity", "unitCode"),
			NetPrice:    text(price, "ChargeAmount"),
			PriceBase:   text(price, "BasisQuantity"),
			Amount:      text(ls, "SpecifiedTradeSettlementLineMonetarySummation/LineTotalAmount"),
			VATCategory: text(ls, "ApplicableTradeTax/CategoryCode"),
			VATRate:     text(ls, "ApplicableTradeTax/RateApplicablePercent"),
			PeriodStart: date(text(ls, "BillingSpecifiedPeriod/StartDateTime/DateTimeString")),
			PeriodEnd:   date(text(ls, "BillingSpecifiedPeriod/EndDateTime/DateTimeString")),
		})
	}

	for _, t := range all(set, "ApplicableTradeTax") {
		d.VAT = append(d.VAT, VATBreakdown{
			Category:        text(t, "CategoryCode"),
			Rate:            text(t, "RateApplicablePercent"),
			Base:            text(t, "BasisAmount"),
			Amount:          text(t, "CalculatedAmount"),
			ExemptionReason: text(t, "ExemptionReason"),
		})
	}

	sum := first(set, "SpecifiedTradeSettlementHeaderMonetarySummation")
	d.Totals = Totals{
		Lines:      text(sum, "LineTotalAmount"),
		Allowances: text(sum, "AllowanceTotalAmount"),
		Charges:    text(sum, "ChargeTotalAmount"),
		Net:        text(sum, "TaxBasisTotalAmount"),
		VAT:        amountIn(sum, "TaxTotalAmount", d.Currency),
		Gross:      text(sum, "GrandTotalAmount"),
		Prepaid:    text(sum, "TotalPrepaidAmount"),
		Rounding:   text(sum, "RoundingAmount"),
		Due:        text(sum, "DuePayableAmount"),
	}

	for _, ref := range all(agr, "AdditionalReferencedDocument") {
		// 916 = supporting document (BG-24); 50 (tender) and 130 (invoiced
		// object) are references, not attachments.
		if tc := text(ref, "TypeCode"); tc != "" && tc != "916" {
			continue
		}
		bin := first(ref, "AttachmentBinaryObject")
		a := Attachment{
			ID:          text(ref, "IssuerAssignedID"),
			Description: text(ref, "Name"),
			URI:         text(ref, "URIID"),
		}
		if bin != nil {
			a.Data = strings.Join(strings.Fields(bin.StringValue()), "")
			a.MimeType, _ = bin.Attr("mimeCode")
			a.Filename, _ = bin.Attr("filename")
		}
		d.Attachments = append(d.Attachments, a)
	}
	return d
}

func ciiParty(p *xmltree.Node) Party {
	if p == nil {
		return Party{}
	}
	addr := first(p, "PostalTradeAddress")
	pt := Party{
		Name:              text(p, "Name"),
		TradingName:       text(p, "SpecifiedLegalOrganization/TradingBusinessName"),
		Street:            text(addr, "LineOne"),
		AdditionalStreet:  strings.Join(append(texts(addr, "LineTwo"), texts(addr, "LineThree")...), ", "),
		Postcode:          text(addr, "PostcodeCode"),
		City:              text(addr, "CityName"),
		Country:           text(addr, "CountryID"),
		ElectronicAddress: text(p, "URIUniversalCommunication/URIID"),
		ContactName:       text(p, "DefinedTradeContact/PersonName"),
		ContactPhone:      text(p, "DefinedTradeContact/TelephoneUniversalCommunication/CompleteNumber"),
		ContactEmail:      text(p, "DefinedTradeContact/EmailURIUniversalCommunication/URIID"),
	}
	if pt.ContactName == "" {
		pt.ContactName = text(p, "DefinedTradeContact/DepartmentName")
	}
	for _, reg := range all(p, "SpecifiedTaxRegistration/ID") {
		v := strings.TrimSpace(reg.StringValue())
		switch s, _ := reg.Attr("schemeID"); s {
		case "VA":
			pt.VATID = v
		case "FC":
			pt.TaxNumber = v
		}
	}
	return pt
}

// ---------- UBL ----------

func readUBL(root *xmltree.Node) *Data {
	credit := root.Local == "CreditNote"
	lineEl, qtyEl, typeEl := "InvoiceLine", "InvoicedQuantity", "InvoiceTypeCode"
	if credit {
		lineEl, qtyEl, typeEl = "CreditNoteLine", "CreditedQuantity", "CreditNoteTypeCode"
	}
	d := &Data{
		Syntax:           "UBL",
		Number:           text(root, "ID"),
		TypeCode:         text(root, typeEl),
		IssueDate:        text(root, "IssueDate"),
		DueDate:          text(root, "DueDate"),
		Notes:            ublNotes(texts(root, "Note")),
		Currency:         text(root, "DocumentCurrencyCode"),
		BuyerReference:   text(root, "BuyerReference"),
		OrderReference:   text(root, "OrderReference/ID"),
		ContractRef:      text(root, "ContractDocumentReference/ID"),
		ProjectReference: text(root, "ProjectReference/ID"),
		PrecedingInvoice: text(root, "BillingReference/InvoiceDocumentReference/ID"),
		DeliveryDate:     text(root, "Delivery/ActualDeliveryDate"),
		PeriodStart:      text(root, "InvoicePeriod/StartDate"),
		PeriodEnd:        text(root, "InvoicePeriod/EndDate"),
		Seller:           ublParty(first(root, "AccountingSupplierParty/Party")),
		Buyer:            ublParty(first(root, "AccountingCustomerParty/Party")),
	}

	pm := first(root, "PaymentMeans")
	d.Payment = Payment{
		MeansCode:   text(pm, "PaymentMeansCode"),
		MeansText:   attr(pm, "PaymentMeansCode", "name"),
		Reference:   text(pm, "PaymentID"),
		IBAN:        text(pm, "PayeeFinancialAccount/ID"),
		AccountName: text(pm, "PayeeFinancialAccount/Name"),
		BIC:         text(pm, "PayeeFinancialAccount/FinancialInstitutionBranch/ID"),
		Terms:       strings.Join(texts(root, "PaymentTerms/Note"), "\n"),
		MandateID:   text(pm, "PaymentMandate/ID"),
		DebitedIBAN: text(pm, "PaymentMandate/PayerFinancialAccount/ID"),
	}
	if d.DueDate == "" { // CreditNote: due date sits in PaymentMeans
		d.DueDate = text(pm, "PaymentDueDate")
	}

	for _, ac := range all(root, "AllowanceCharge") {
		d.AllowancesCharges = append(d.AllowancesCharges, AllowanceCharge{
			Charge:      text(ac, "ChargeIndicator") == "true",
			Amount:      text(ac, "Amount"),
			BaseAmount:  text(ac, "BaseAmount"),
			Percent:     text(ac, "MultiplierFactorNumeric"),
			Reason:      text(ac, "AllowanceChargeReason"),
			VATCategory: text(ac, "TaxCategory/ID"),
			VATRate:     text(ac, "TaxCategory/Percent"),
		})
	}

	for _, li := range all(root, lineEl) {
		item := first(li, "Item")
		d.Lines = append(d.Lines, Line{
			ID:          text(li, "ID"),
			Note:        strings.Join(texts(li, "Note"), "\n"),
			Name:        text(item, "Name"),
			Description: text(item, "Description"),
			SellerID:    text(item, "SellersItemIdentification/ID"),
			Quantity:    text(li, qtyEl),
			Unit:        attr(li, qtyEl, "unitCode"),
			NetPrice:    text(li, "Price/PriceAmount"),
			PriceBase:   text(li, "Price/BaseQuantity"),
			Amount:      text(li, "LineExtensionAmount"),
			VATCategory: text(item, "ClassifiedTaxCategory/ID"),
			VATRate:     text(item, "ClassifiedTaxCategory/Percent"),
			PeriodStart: text(li, "InvoicePeriod/StartDate"),
			PeriodEnd:   text(li, "InvoicePeriod/EndDate"),
		})
	}

	// The tax total in the invoice currency carries the breakdown; a second
	// one may give the VAT in the accounting currency.
	var taxTotal *xmltree.Node
	for _, tt := range all(root, "TaxTotal") {
		if c := attr(tt, "TaxAmount", "currencyID"); taxTotal == nil || c == d.Currency {
			taxTotal = tt
			if c == d.Currency {
				break
			}
		}
	}
	for _, st := range all(taxTotal, "TaxSubtotal") {
		d.VAT = append(d.VAT, VATBreakdown{
			Category:        text(st, "TaxCategory/ID"),
			Rate:            text(st, "TaxCategory/Percent"),
			Base:            text(st, "TaxableAmount"),
			Amount:          text(st, "TaxAmount"),
			ExemptionReason: text(st, "TaxCategory/TaxExemptionReason"),
		})
	}

	sum := first(root, "LegalMonetaryTotal")
	d.Totals = Totals{
		Lines:      text(sum, "LineExtensionAmount"),
		Allowances: text(sum, "AllowanceTotalAmount"),
		Charges:    text(sum, "ChargeTotalAmount"),
		Net:        text(sum, "TaxExclusiveAmount"),
		VAT:        text(taxTotal, "TaxAmount"),
		Gross:      text(sum, "TaxInclusiveAmount"),
		Prepaid:    text(sum, "PrepaidAmount"),
		Rounding:   text(sum, "PayableRoundingAmount"),
		Due:        text(sum, "PayableAmount"),
	}

	for _, ref := range all(root, "AdditionalDocumentReference") {
		// DocumentTypeCode 50 (tender) and 130 (invoiced object) are
		// references, not attachments.
		if tc := text(ref, "DocumentTypeCode"); tc == "50" || tc == "130" {
			continue
		}
		bin := first(ref, "Attachment/EmbeddedDocumentBinaryObject")
		a := Attachment{
			ID:          text(ref, "ID"),
			Description: text(ref, "DocumentDescription"),
			URI:         text(ref, "Attachment/ExternalReference/URI"),
		}
		if bin != nil {
			a.Data = strings.Join(strings.Fields(bin.StringValue()), "")
			a.MimeType, _ = bin.Attr("mimeCode")
			a.Filename, _ = bin.Attr("filename")
		}
		d.Attachments = append(d.Attachments, a)
	}
	return d
}

// ublNotes drops the subject code that XRechnung puts in front of a UBL
// note ("#ADU#text"); CII has it in an element of its own.
func ublNotes(notes []string) []string {
	for i, n := range notes {
		if len(n) > 2 && n[0] == '#' {
			if end := strings.IndexByte(n[1:], '#'); end > 0 && end <= 4 {
				notes[i] = strings.TrimSpace(n[end+2:])
			}
		}
	}
	return notes
}

func ublParty(p *xmltree.Node) Party {
	if p == nil {
		return Party{}
	}
	addr := first(p, "PostalAddress")
	pt := Party{
		Name:              text(p, "PartyLegalEntity/RegistrationName"),
		TradingName:       text(p, "PartyName/Name"),
		Street:            text(addr, "StreetName"),
		AdditionalStreet:  strings.Join(append(texts(addr, "AdditionalStreetName"), texts(addr, "AddressLine/Line")...), ", "),
		Postcode:          text(addr, "PostalZone"),
		City:              text(addr, "CityName"),
		Country:           text(addr, "Country/IdentificationCode"),
		ElectronicAddress: text(p, "EndpointID"),
		ContactName:       text(p, "Contact/Name"),
		ContactPhone:      text(p, "Contact/Telephone"),
		ContactEmail:      text(p, "Contact/ElectronicMail"),
	}
	if pt.Name == "" {
		pt.Name, pt.TradingName = pt.TradingName, ""
	}
	for _, ts := range all(p, "PartyTaxScheme") {
		v := text(ts, "CompanyID")
		if text(ts, "TaxScheme/ID") == "VAT" {
			pt.VATID = v
		} else {
			pt.TaxNumber = v
		}
	}
	return pt
}
