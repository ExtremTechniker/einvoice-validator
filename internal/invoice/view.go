package invoice

import (
	"errors"
	"strconv"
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
	return (&reader{}).read(d)
}

// ReadDocument is Read for a parsed document; with origins it also notes
// where each field comes from (see Origins).
func ReadDocument(doc *xmltree.Document, withOrigins bool) (*Data, Origins, error) {
	var o Origins
	if withOrigins {
		o = Origins{}
	}
	r := &reader{o: o}
	d, err := r.read(doc)
	return d, o, err
}

func (r *reader) read(doc *xmltree.Document) (*Data, error) {
	root := doc.Element()
	if root == nil {
		return nil, ErrNotInvoice
	}
	switch {
	case root.Local == "CrossIndustryInvoice" && strings.HasPrefix(root.Space, "urn:un:unece:uncefact:data:standard:CrossIndustryInvoice"):
		return r.cii(root), nil
	case root.Local == "Invoice" && strings.HasPrefix(root.Space, "urn:oasis:names:specification:ubl:schema:xsd:Invoice-2"),
		root.Local == "CreditNote" && strings.HasPrefix(root.Space, "urn:oasis:names:specification:ubl:schema:xsd:CreditNote-2"):
		return r.ubl(root), nil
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

func attr(n *xmltree.Node, path, name string) string {
	if e := first(n, path); e != nil {
		v, _ := e.Attr(name)
		return v
	}
	return ""
}

// text reads the element at path and notes it as the origin of key.
func (r *reader) text(key string, n *xmltree.Node, path string) string {
	if e := first(n, path); e != nil {
		v := strings.TrimSpace(e.StringValue())
		if v != "" {
			r.note(key, e)
		}
		return v
	}
	return ""
}

// texts reads all elements at path; key gets the first one, key.i each.
// An empty key notes nothing.
func (r *reader) texts(key string, n *xmltree.Node, path string) []string {
	var out []string
	for _, e := range all(n, path) {
		if t := strings.TrimSpace(e.StringValue()); t != "" {
			if key != "" {
				if len(out) == 0 {
					r.note(key, e)
				}
				r.note(key+"."+strconv.Itoa(len(out)), e)
			}
			out = append(out, t)
		}
	}
	return out
}

func (r *reader) attr(key string, n *xmltree.Node, path, name string) string {
	if e := first(n, path); e != nil {
		v, _ := e.Attr(name)
		if v != "" {
			r.note(key, e)
		}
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
func (r *reader) amountIn(key string, n *xmltree.Node, path, currency string) string {
	els := all(n, path)
	for _, e := range els {
		if c, ok := e.Attr("currencyID"); ok && c == currency {
			r.note(key, e)
			return strings.TrimSpace(e.StringValue())
		}
	}
	if len(els) > 0 {
		r.note(key, els[0])
		return strings.TrimSpace(els[0].StringValue())
	}
	return ""
}

// ---------- CII ----------

func (r *reader) cii(root *xmltree.Node) *Data {
	doc := first(root, "ExchangedDocument")
	tx := first(root, "SupplyChainTradeTransaction")
	agr := first(tx, "ApplicableHeaderTradeAgreement")
	set := first(tx, "ApplicableHeaderTradeSettlement")
	d := &Data{
		Syntax:           "CII",
		Number:           r.text("number", doc, "ID"),
		TypeCode:         r.text("type_code", doc, "TypeCode"),
		IssueDate:        date(r.text("issue_date", doc, "IssueDateTime/DateTimeString")),
		Notes:            r.texts("notes", doc, "IncludedNote/Content"),
		BuyerReference:   r.text("buyer_reference", agr, "BuyerReference"),
		OrderReference:   r.text("order_reference", agr, "BuyerOrderReferencedDocument/IssuerAssignedID"),
		ContractRef:      r.text("contract_reference", agr, "ContractReferencedDocument/IssuerAssignedID"),
		ProjectReference: r.text("project_reference", agr, "SpecifiedProcuringProject/ID"),
		DeliveryDate:     date(r.text("delivery_date", tx, "ApplicableHeaderTradeDelivery/ActualDeliverySupplyChainEvent/OccurrenceDateTime/DateTimeString")),
		Currency:         r.text("currency", set, "InvoiceCurrencyCode"),
		PrecedingInvoice: r.text("preceding_invoice", set, "InvoiceReferencedDocument/IssuerAssignedID"),
		PeriodStart:      date(r.text("period_start", set, "BillingSpecifiedPeriod/StartDateTime/DateTimeString")),
		PeriodEnd:        date(r.text("period_end", set, "BillingSpecifiedPeriod/EndDateTime/DateTimeString")),
		DueDate:          date(r.text("due_date", set, "SpecifiedTradePaymentTerms/DueDateDateTime/DateTimeString")),
		Seller:           r.ciiParty("seller.", first(agr, "SellerTradeParty")),
		Buyer:            r.ciiParty("buyer.", first(agr, "BuyerTradeParty")),
	}

	pm := first(set, "SpecifiedTradeSettlementPaymentMeans")
	d.Payment = Payment{
		MeansCode:   r.text("payment.means_code", pm, "TypeCode"),
		MeansText:   r.text("payment.means_text", pm, "Information"),
		Reference:   r.text("payment.reference", set, "PaymentReference"),
		IBAN:        r.text("payment.iban", pm, "PayeePartyCreditorFinancialAccount/IBANID"),
		AccountName: r.text("payment.account_name", pm, "PayeePartyCreditorFinancialAccount/AccountName"),
		BIC:         r.text("payment.bic", pm, "PayeeSpecifiedCreditorFinancialInstitution/BICID"),
		Terms:       strings.Join(r.texts("payment.terms", set, "SpecifiedTradePaymentTerms/Description"), "\n"),
		MandateID:   r.text("payment.mandate_id", set, "SpecifiedTradePaymentTerms/DirectDebitMandateID"),
		DebitedIBAN: r.text("payment.debited_iban", pm, "PayerPartyDebtorFinancialAccount/IBANID"),
	}
	if d.Payment.IBAN == "" {
		d.Payment.IBAN = r.text("payment.iban", pm, "PayeePartyCreditorFinancialAccount/ProprietaryID")
	}

	for i, ac := range all(set, "SpecifiedTradeAllowanceCharge") {
		k := "allowances_charges." + strconv.Itoa(i) + "."
		d.AllowancesCharges = append(d.AllowancesCharges, AllowanceCharge{
			Charge:      r.text(k+"charge", ac, "ChargeIndicator/Indicator") == "true",
			Amount:      r.text(k+"amount", ac, "ActualAmount"),
			BaseAmount:  r.text(k+"base_amount", ac, "BasisAmount"),
			Percent:     r.text(k+"percent", ac, "CalculationPercent"),
			Reason:      r.text(k+"reason", ac, "Reason"),
			VATCategory: r.text(k+"vat_category", ac, "CategoryTradeTax/CategoryCode"),
			VATRate:     r.text(k+"vat_rate", ac, "CategoryTradeTax/RateApplicablePercent"),
		})
		r.group(k, ac)
	}

	for i, li := range all(tx, "IncludedSupplyChainTradeLineItem") {
		k := "lines." + strconv.Itoa(i) + "."
		price := first(li, "SpecifiedLineTradeAgreement/NetPriceProductTradePrice")
		ls := first(li, "SpecifiedLineTradeSettlement")
		d.Lines = append(d.Lines, Line{
			ID:          r.text(k+"id", li, "AssociatedDocumentLineDocument/LineID"),
			Note:        strings.Join(r.texts(k+"note", li, "AssociatedDocumentLineDocument/IncludedNote/Content"), "\n"),
			Name:        r.text(k+"name", li, "SpecifiedTradeProduct/Name"),
			Description: r.text(k+"description", li, "SpecifiedTradeProduct/Description"),
			SellerID:    r.text(k+"seller_id", li, "SpecifiedTradeProduct/SellerAssignedID"),
			Quantity:    r.text(k+"quantity", li, "SpecifiedLineTradeDelivery/BilledQuantity"),
			Unit:        r.attr(k+"unit", li, "SpecifiedLineTradeDelivery/BilledQuantity", "unitCode"),
			NetPrice:    r.text(k+"net_price", price, "ChargeAmount"),
			PriceBase:   r.text(k+"price_base", price, "BasisQuantity"),
			Amount:      r.text(k+"amount", ls, "SpecifiedTradeSettlementLineMonetarySummation/LineTotalAmount"),
			VATCategory: r.text(k+"vat_category", ls, "ApplicableTradeTax/CategoryCode"),
			VATRate:     r.text(k+"vat_rate", ls, "ApplicableTradeTax/RateApplicablePercent"),
			PeriodStart: date(r.text(k+"period_start", ls, "BillingSpecifiedPeriod/StartDateTime/DateTimeString")),
			PeriodEnd:   date(r.text(k+"period_end", ls, "BillingSpecifiedPeriod/EndDateTime/DateTimeString")),
		})
		r.group(k, li)
	}

	for i, t := range all(set, "ApplicableTradeTax") {
		k := "vat." + strconv.Itoa(i) + "."
		d.VAT = append(d.VAT, VATBreakdown{
			Category:        r.text(k+"category", t, "CategoryCode"),
			Rate:            r.text(k+"rate", t, "RateApplicablePercent"),
			Base:            r.text(k+"base", t, "BasisAmount"),
			Amount:          r.text(k+"amount", t, "CalculatedAmount"),
			ExemptionReason: r.text(k+"exemption_reason", t, "ExemptionReason"),
		})
		r.group(k, t)
	}

	sum := first(set, "SpecifiedTradeSettlementHeaderMonetarySummation")
	d.Totals = Totals{
		Lines:      r.text("totals.lines", sum, "LineTotalAmount"),
		Allowances: r.text("totals.allowances", sum, "AllowanceTotalAmount"),
		Charges:    r.text("totals.charges", sum, "ChargeTotalAmount"),
		Net:        r.text("totals.net", sum, "TaxBasisTotalAmount"),
		VAT:        r.amountIn("totals.vat", sum, "TaxTotalAmount", d.Currency),
		Gross:      r.text("totals.gross", sum, "GrandTotalAmount"),
		Prepaid:    r.text("totals.prepaid", sum, "TotalPrepaidAmount"),
		Rounding:   r.text("totals.rounding", sum, "RoundingAmount"),
		Due:        r.text("totals.due", sum, "DuePayableAmount"),
	}

	for _, ref := range all(agr, "AdditionalReferencedDocument") {
		// 916 = supporting document (BG-24); 50 (tender) and 130 (invoiced
		// object) are references, not attachments.
		if tc := text(ref, "TypeCode"); tc != "" && tc != "916" {
			continue
		}
		k := "attachments." + strconv.Itoa(len(d.Attachments)) + "."
		bin := first(ref, "AttachmentBinaryObject")
		a := Attachment{
			ID:          r.text(k+"id", ref, "IssuerAssignedID"),
			Description: r.text(k+"description", ref, "Name"),
			URI:         r.text(k+"uri", ref, "URIID"),
		}
		if bin != nil {
			a.Data = strings.Join(strings.Fields(bin.StringValue()), "")
			a.MimeType, _ = bin.Attr("mimeCode")
			a.Filename, _ = bin.Attr("filename")
			r.note(k+"data", bin)
		}
		d.Attachments = append(d.Attachments, a)
		r.group(k, ref)
	}
	return d
}

func (r *reader) ciiParty(k string, p *xmltree.Node) Party {
	if p == nil {
		return Party{}
	}
	addr := first(p, "PostalTradeAddress")
	pt := Party{
		Name:              r.text(k+"name", p, "Name"),
		TradingName:       r.text(k+"trading_name", p, "SpecifiedLegalOrganization/TradingBusinessName"),
		Street:            r.text(k+"street", addr, "LineOne"),
		AdditionalStreet:  strings.Join(append(r.texts(k+"additional_street", addr, "LineTwo"), r.texts("", addr, "LineThree")...), ", "),
		Postcode:          r.text(k+"postcode", addr, "PostcodeCode"),
		City:              r.text(k+"city", addr, "CityName"),
		Country:           r.text(k+"country", addr, "CountryID"),
		ElectronicAddress: r.text(k+"electronic_address", p, "URIUniversalCommunication/URIID"),
		ContactName:       r.text(k+"contact_name", p, "DefinedTradeContact/PersonName"),
		ContactPhone:      r.text(k+"contact_phone", p, "DefinedTradeContact/TelephoneUniversalCommunication/CompleteNumber"),
		ContactEmail:      r.text(k+"contact_email", p, "DefinedTradeContact/EmailURIUniversalCommunication/URIID"),
	}
	if pt.ContactName == "" {
		pt.ContactName = r.text(k+"contact_name", p, "DefinedTradeContact/DepartmentName")
	}
	for _, reg := range all(p, "SpecifiedTaxRegistration/ID") {
		v := strings.TrimSpace(reg.StringValue())
		switch s, _ := reg.Attr("schemeID"); s {
		case "VA":
			pt.VATID = v
			r.note(k+"vat_id", reg)
		case "FC":
			pt.TaxNumber = v
			r.note(k+"tax_number", reg)
		}
	}
	r.group(k, p)
	return pt
}

// ---------- UBL ----------

func (r *reader) ubl(root *xmltree.Node) *Data {
	credit := root.Local == "CreditNote"
	lineEl, qtyEl, typeEl := "InvoiceLine", "InvoicedQuantity", "InvoiceTypeCode"
	if credit {
		lineEl, qtyEl, typeEl = "CreditNoteLine", "CreditedQuantity", "CreditNoteTypeCode"
	}
	d := &Data{
		Syntax:           "UBL",
		Number:           r.text("number", root, "ID"),
		TypeCode:         r.text("type_code", root, typeEl),
		IssueDate:        r.text("issue_date", root, "IssueDate"),
		DueDate:          r.text("due_date", root, "DueDate"),
		Notes:            ublNotes(r.texts("notes", root, "Note")),
		Currency:         r.text("currency", root, "DocumentCurrencyCode"),
		BuyerReference:   r.text("buyer_reference", root, "BuyerReference"),
		OrderReference:   r.text("order_reference", root, "OrderReference/ID"),
		ContractRef:      r.text("contract_reference", root, "ContractDocumentReference/ID"),
		ProjectReference: r.text("project_reference", root, "ProjectReference/ID"),
		PrecedingInvoice: r.text("preceding_invoice", root, "BillingReference/InvoiceDocumentReference/ID"),
		DeliveryDate:     r.text("delivery_date", root, "Delivery/ActualDeliveryDate"),
		PeriodStart:      r.text("period_start", root, "InvoicePeriod/StartDate"),
		PeriodEnd:        r.text("period_end", root, "InvoicePeriod/EndDate"),
		Seller:           r.ublParty("seller.", first(root, "AccountingSupplierParty/Party")),
		Buyer:            r.ublParty("buyer.", first(root, "AccountingCustomerParty/Party")),
	}

	pm := first(root, "PaymentMeans")
	d.Payment = Payment{
		MeansCode:   r.text("payment.means_code", pm, "PaymentMeansCode"),
		MeansText:   r.attr("payment.means_text", pm, "PaymentMeansCode", "name"),
		Reference:   r.text("payment.reference", pm, "PaymentID"),
		IBAN:        r.text("payment.iban", pm, "PayeeFinancialAccount/ID"),
		AccountName: r.text("payment.account_name", pm, "PayeeFinancialAccount/Name"),
		BIC:         r.text("payment.bic", pm, "PayeeFinancialAccount/FinancialInstitutionBranch/ID"),
		Terms:       strings.Join(r.texts("payment.terms", root, "PaymentTerms/Note"), "\n"),
		MandateID:   r.text("payment.mandate_id", pm, "PaymentMandate/ID"),
		DebitedIBAN: r.text("payment.debited_iban", pm, "PaymentMandate/PayerFinancialAccount/ID"),
	}
	if d.DueDate == "" { // CreditNote: due date sits in PaymentMeans
		d.DueDate = r.text("due_date", pm, "PaymentDueDate")
	}

	for i, ac := range all(root, "AllowanceCharge") {
		k := "allowances_charges." + strconv.Itoa(i) + "."
		d.AllowancesCharges = append(d.AllowancesCharges, AllowanceCharge{
			Charge:      r.text(k+"charge", ac, "ChargeIndicator") == "true",
			Amount:      r.text(k+"amount", ac, "Amount"),
			BaseAmount:  r.text(k+"base_amount", ac, "BaseAmount"),
			Percent:     r.text(k+"percent", ac, "MultiplierFactorNumeric"),
			Reason:      r.text(k+"reason", ac, "AllowanceChargeReason"),
			VATCategory: r.text(k+"vat_category", ac, "TaxCategory/ID"),
			VATRate:     r.text(k+"vat_rate", ac, "TaxCategory/Percent"),
		})
		r.group(k, ac)
	}

	for i, li := range all(root, lineEl) {
		k := "lines." + strconv.Itoa(i) + "."
		item := first(li, "Item")
		d.Lines = append(d.Lines, Line{
			ID:          r.text(k+"id", li, "ID"),
			Note:        strings.Join(r.texts(k+"note", li, "Note"), "\n"),
			Name:        r.text(k+"name", item, "Name"),
			Description: r.text(k+"description", item, "Description"),
			SellerID:    r.text(k+"seller_id", item, "SellersItemIdentification/ID"),
			Quantity:    r.text(k+"quantity", li, qtyEl),
			Unit:        r.attr(k+"unit", li, qtyEl, "unitCode"),
			NetPrice:    r.text(k+"net_price", li, "Price/PriceAmount"),
			PriceBase:   r.text(k+"price_base", li, "Price/BaseQuantity"),
			Amount:      r.text(k+"amount", li, "LineExtensionAmount"),
			VATCategory: r.text(k+"vat_category", item, "ClassifiedTaxCategory/ID"),
			VATRate:     r.text(k+"vat_rate", item, "ClassifiedTaxCategory/Percent"),
			PeriodStart: r.text(k+"period_start", li, "InvoicePeriod/StartDate"),
			PeriodEnd:   r.text(k+"period_end", li, "InvoicePeriod/EndDate"),
		})
		r.group(k, li)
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
	for i, st := range all(taxTotal, "TaxSubtotal") {
		k := "vat." + strconv.Itoa(i) + "."
		d.VAT = append(d.VAT, VATBreakdown{
			Category:        r.text(k+"category", st, "TaxCategory/ID"),
			Rate:            r.text(k+"rate", st, "TaxCategory/Percent"),
			Base:            r.text(k+"base", st, "TaxableAmount"),
			Amount:          r.text(k+"amount", st, "TaxAmount"),
			ExemptionReason: r.text(k+"exemption_reason", st, "TaxCategory/TaxExemptionReason"),
		})
		r.group(k, st)
	}

	sum := first(root, "LegalMonetaryTotal")
	d.Totals = Totals{
		Lines:      r.text("totals.lines", sum, "LineExtensionAmount"),
		Allowances: r.text("totals.allowances", sum, "AllowanceTotalAmount"),
		Charges:    r.text("totals.charges", sum, "ChargeTotalAmount"),
		Net:        r.text("totals.net", sum, "TaxExclusiveAmount"),
		VAT:        r.text("totals.vat", taxTotal, "TaxAmount"),
		Gross:      r.text("totals.gross", sum, "TaxInclusiveAmount"),
		Prepaid:    r.text("totals.prepaid", sum, "PrepaidAmount"),
		Rounding:   r.text("totals.rounding", sum, "PayableRoundingAmount"),
		Due:        r.text("totals.due", sum, "PayableAmount"),
	}

	for _, ref := range all(root, "AdditionalDocumentReference") {
		// DocumentTypeCode 50 (tender) and 130 (invoiced object) are
		// references, not attachments.
		if tc := text(ref, "DocumentTypeCode"); tc == "50" || tc == "130" {
			continue
		}
		k := "attachments." + strconv.Itoa(len(d.Attachments)) + "."
		bin := first(ref, "Attachment/EmbeddedDocumentBinaryObject")
		a := Attachment{
			ID:          r.text(k+"id", ref, "ID"),
			Description: r.text(k+"description", ref, "DocumentDescription"),
			URI:         r.text(k+"uri", ref, "Attachment/ExternalReference/URI"),
		}
		if bin != nil {
			a.Data = strings.Join(strings.Fields(bin.StringValue()), "")
			a.MimeType, _ = bin.Attr("mimeCode")
			a.Filename, _ = bin.Attr("filename")
			r.note(k+"data", bin)
		}
		d.Attachments = append(d.Attachments, a)
		r.group(k, ref)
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

func (r *reader) ublParty(k string, p *xmltree.Node) Party {
	if p == nil {
		return Party{}
	}
	addr := first(p, "PostalAddress")
	pt := Party{
		Name:              r.text(k+"name", p, "PartyLegalEntity/RegistrationName"),
		TradingName:       r.text(k+"trading_name", p, "PartyName/Name"),
		Street:            r.text(k+"street", addr, "StreetName"),
		AdditionalStreet:  strings.Join(append(r.texts(k+"additional_street", addr, "AdditionalStreetName"), r.texts("", addr, "AddressLine/Line")...), ", "),
		Postcode:          r.text(k+"postcode", addr, "PostalZone"),
		City:              r.text(k+"city", addr, "CityName"),
		Country:           r.text(k+"country", addr, "Country/IdentificationCode"),
		ElectronicAddress: r.text(k+"electronic_address", p, "EndpointID"),
		ContactName:       r.text(k+"contact_name", p, "Contact/Name"),
		ContactPhone:      r.text(k+"contact_phone", p, "Contact/Telephone"),
		ContactEmail:      r.text(k+"contact_email", p, "Contact/ElectronicMail"),
	}
	if pt.Name == "" {
		pt.Name, pt.TradingName = pt.TradingName, ""
		r.rename(k+"trading_name", k+"name")
	}
	for _, ts := range all(p, "PartyTaxScheme") {
		v := text(ts, "CompanyID")
		if text(ts, "TaxScheme/ID") == "VAT" {
			pt.VATID = v
			r.note(k+"vat_id", first(ts, "CompanyID"))
		} else {
			pt.TaxNumber = v
			r.note(k+"tax_number", first(ts, "CompanyID"))
		}
	}
	r.group(k, p)
	return pt
}
