// rechnungsprüfer.eu – shows an invoice (invoice.Data from the validator as
// JSON) as a document people read: parties, lines, totals, VAT, payment,
// attachments. Used by the XRechnung viewer and the installed app. Everything
// from the invoice is inserted as text, never as HTML.
"use strict";

window.InvoiceView = (function () {
  // ---------- files ----------
  const urls = [];
  function blobURL(content, type) {
    const u = URL.createObjectURL(new Blob([content], { type }));
    urls.push(u);
    return u;
  }
  // Attachments are offered as same-origin blob: URLs; opened in a tab, the
  // browser renders them as their type. Only types that cannot act as a page
  // keep theirs, everything else (HTML, SVG, XML, …) becomes a plain download.
  const SAFE_TYPES = new Set([
    "application/pdf", "image/png", "image/jpeg", "image/gif", "text/csv",
    "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
    "application/vnd.oasis.opendocument.spreadsheet",
  ]);
  const safeType = (t) => (SAFE_TYPES.has((t || "").toLowerCase().trim()) ? t.toLowerCase().trim() : "application/octet-stream");
  function base64Bytes(s) {
    try {
      const bin = atob(s);
      const out = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
      return out;
    } catch { return new Uint8Array(0); }
  }

  // ---------- code lists (EN 16931 / UNTDID / UN/ECE Rec. 20) ----------
  const TYPES = {
    "326": "Teilrechnung", "380": "Rechnung", "381": "Gutschrift", "383": "Belastungsanzeige",
    "384": "Rechnungskorrektur", "386": "Vorauszahlungsrechnung", "389": "Rechnung (Gutschriftverfahren)",
    "261": "Gutschrift (Gutschriftverfahren)", "751": "Rechnungsinformation",
    "875": "Abschlagsrechnung", "876": "Teilschlussrechnung", "877": "Schlussrechnung",
  };
  const MEANS = {
    "1": "nicht angegeben", "10": "Barzahlung", "20": "Scheck", "30": "Überweisung", "31": "Überweisung",
    "42": "Zahlung auf Bankkonto", "48": "Kartenzahlung", "49": "Lastschrift", "54": "Kreditkarte",
    "55": "Debitkarte", "57": "Dauerauftrag", "58": "SEPA-Überweisung", "59": "SEPA-Lastschrift",
    "68": "Online-Zahlung", "97": "Verrechnung", "ZZZ": "sonstige Zahlungsart",
  };
  const DEBIT = new Set(["49", "59"]);
  const VAT_CATEGORIES = {
    S: "", Z: "Nullsatz", E: "steuerbefreit", AE: "Steuerschuldnerschaft des Leistungsempfängers (Reverse Charge)",
    K: "innergemeinschaftliche Lieferung, steuerfrei", G: "Ausfuhr, steuerfrei", O: "nicht steuerbar",
    L: "IGIC (Kanaren)", M: "IPSI (Ceuta, Melilla)",
  };
  const UNITS = {
    C62: "Stück", H87: "Stück", XPP: "Stück", EA: "Stück", PCE: "Stück", HUR: "Std.", DAY: "Tag",
    MIN: "Min.", WEE: "Woche", MON: "Monat", ANN: "Jahr", KGM: "kg", GRM: "g", TNE: "t", MTR: "m",
    KMT: "km", MTK: "m²", MTQ: "m³", LTR: "l", MLT: "ml", LS: "pauschal", SET: "Satz", PR: "Paar",
    P1: "%", KWH: "kWh", MWH: "MWh", XBX: "Karton", XPK: "Packung", XPX: "Palette", E48: "Leistung",
  };

  // ---------- formatting ----------
  let currency = "EUR";
  const nf = (min, max) => new Intl.NumberFormat("de-DE", { minimumFractionDigits: min, maximumFractionDigits: max });
  const num = (v, min = 0, max = 4) => (v === undefined || v === "" || isNaN(+v) ? (v || "") : nf(min, max).format(+v));
  function money(v, max = 2) {
    if (v === undefined || v === "") return "";
    if (isNaN(+v)) return v;
    try {
      return new Intl.NumberFormat("de-DE", { style: "currency", currency, minimumFractionDigits: 2, maximumFractionDigits: max }).format(+v);
    } catch {
      return `${num(v, 2, max)} ${currency}`;
    }
  }
  const date = (d) => (/^\d{4}-\d{2}-\d{2}$/.test(d || "") ? `${d.slice(8, 10)}.${d.slice(5, 7)}.${d.slice(0, 4)}` : (d || ""));
  const period = (a, b) => (a || b ? `${date(a) || "…"} – ${date(b) || "…"}` : "");
  const rate = (r) => (r === undefined || r === "" ? "" : `${num(r, 0, 2)} %`);
  const iban = (s) => (s || "").replace(/\s+/g, "").replace(/(.{4})(?=.)/g, "$1 ");
  let regionNames = null;
  try { regionNames = new Intl.DisplayNames(["de"], { type: "region" }); } catch { /* old browser */ }
  const country = (c) => { try { return (regionNames && c && regionNames.of(c)) || c || ""; } catch { return c; } };

  // ---------- DOM helpers (text only) ----------
  function el(tag, cls, ...kids) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    for (const k of kids.flat()) {
      if (k === null || k === undefined || k === false || k === "") continue;
      e.append(k instanceof Node ? k : String(k));
    }
    return e;
  }
  const lines = (...parts) => {
    const out = [];
    for (const p of parts.filter(Boolean)) { if (out.length) out.push(el("br")); out.push(p); }
    return out;
  };
  // definition rows; empty values are left out
  function facts(rows, cls = "") {
    const dl = el("dl", "grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm " + cls);
    for (const [k, v] of rows) {
      if (!v) continue;
      dl.append(el("dt", "text-slate-500 dark:text-slate-400", k), el("dd", "break-words text-slate-900 dark:text-slate-100", v));
    }
    return dl.childElementCount ? dl : null;
  }
  const heading = (t) => el("h3", "text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400", t);

  // ---------- invoice ----------
  function party(p, title) {
    if (!p) return null;
    const trading = p.trading_name && p.trading_name !== p.name ? p.trading_name : "";
    const place = [p.postcode, p.city].filter(Boolean).join(" ");
    const box = el("div", "space-y-2",
      heading(title),
      el("p", "leading-relaxed", lines(
        el("strong", "text-slate-900 dark:text-white", p.name || trading || "–"),
        p.name ? trading : "", p.street, p.additional_street, place,
        p.country && p.country !== "DE" ? country(p.country) : "")),
    );
    const contact = facts([
      ["Kontakt", p.contact_name], ["Telefon", p.contact_phone], ["E-Mail", p.contact_email],
    ]);
    if (contact) box.append(contact);
    return box;
  }

  function vatLabel(cat, r) {
    const name = VAT_CATEGORIES[cat];
    if (cat === "S" || name === undefined) return rate(r) || cat || "";
    return r && +r !== 0 ? `${rate(r)} (${name})` : name;
  }

  function render(doc, d, src) {
    currency = d.currency || "EUR";
    while (urls.length) URL.revokeObjectURL(urls.pop());
    doc.replaceChildren();
    const title = TYPES[d.type_code] || (d.type_code ? `Rechnung (Art ${d.type_code})` : "Rechnung");

    // head: seller left, document data right
    const head = el("div", "grid gap-8 border-b border-slate-200 p-6 sm:grid-cols-2 sm:p-8 dark:border-slate-800");
    head.append(party(d.seller, "Von"));
    const meta = el("div", "space-y-3 sm:text-right",
      el("h2", "text-2xl font-bold tracking-tight", title),
      facts([
        ["Nummer", d.number],
        ["Datum", date(d.issue_date)],
        ["Fällig am", date(d.due_date)],
        ["Lieferdatum", date(d.delivery_date)],
        ["Leistungszeitraum", period(d.period_start, d.period_end)],
        ["Leitweg-ID / Käuferreferenz", d.buyer_reference],
        ["Bestellung", d.order_reference],
        ["Vertrag", d.contract_reference],
        ["Projekt", d.project_reference],
        ["Bezug auf Rechnung", d.preceding_invoice],
      ], "sm:ml-auto sm:w-fit sm:text-left"),
    );
    head.append(meta);
    doc.append(head);

    const body = el("div", "space-y-8 p-6 sm:p-8");
    doc.append(body);
    body.append(party(d.buyer, "An"));

    // lines
    if (d.lines && d.lines.length) {
      const table = el("table", "w-full min-w-[36rem] text-left text-sm");
      table.append(el("thead", "",
        el("tr", "border-b border-slate-300 text-xs uppercase tracking-wider text-slate-500 dark:border-slate-700 dark:text-slate-400",
          el("th", "py-2 pr-3 font-semibold", "Pos."),
          el("th", "py-2 pr-3 font-semibold", "Bezeichnung"),
          el("th", "py-2 pr-3 text-right font-semibold", "Menge"),
          el("th", "py-2 pr-3 text-right font-semibold", "Einzelpreis"),
          el("th", "py-2 pr-3 text-right font-semibold", "USt."),
          el("th", "py-2 text-right font-semibold", "Betrag"))));
      const tb = el("tbody");
      for (const l of d.lines) {
        const desc = el("td", "py-3 pr-3 align-top",
          el("span", "font-medium text-slate-900 dark:text-white", l.name || "–"));
        const extra = [l.description !== l.name ? l.description : "", l.note,
          l.period_start || l.period_end ? "Zeitraum: " + period(l.period_start, l.period_end) : "",
          l.seller_id ? "Art.-Nr.: " + l.seller_id : ""].filter(Boolean);
        for (const x of extra) desc.append(el("span", "mt-0.5 block whitespace-pre-line text-xs text-slate-500 dark:text-slate-400", x));
        const unit = UNITS[l.unit] || l.unit || "";
        const per = l.price_base && +l.price_base !== 1 ? ` / ${num(l.price_base)} ${unit}` : "";
        tb.append(el("tr", "border-b border-slate-200 dark:border-slate-800",
          el("td", "py-3 pr-3 align-top tabular-nums text-slate-500 dark:text-slate-400", l.id),
          desc,
          el("td", "whitespace-nowrap py-3 pr-3 text-right align-top tabular-nums", `${num(l.quantity)} ${unit}`.trim()),
          el("td", "whitespace-nowrap py-3 pr-3 text-right align-top tabular-nums", money(l.net_price, 4) + per),
          el("td", "whitespace-nowrap py-3 pr-3 text-right align-top tabular-nums", vatLabel(l.vat_category, l.vat_rate)),
          el("td", "whitespace-nowrap py-3 text-right align-top font-medium tabular-nums text-slate-900 dark:text-white", money(l.amount))));
      }
      table.append(tb);
      body.append(el("div", "hidden overflow-x-auto sm:block print:block", table));
      // narrow screens: one block per position instead of a wide table
      const stack = el("ul", "divide-y divide-slate-200 border-y border-slate-200 sm:hidden print:hidden dark:divide-slate-800 dark:border-slate-800");
      for (const l of d.lines) {
        const unit = UNITS[l.unit] || l.unit || "";
        stack.append(el("li", "py-3 text-sm",
          el("div", "flex justify-between gap-4",
            el("span", "font-medium text-slate-900 dark:text-white", l.name || "–"),
            el("span", "whitespace-nowrap font-medium tabular-nums text-slate-900 dark:text-white", money(l.amount))),
          el("div", "mt-0.5 text-xs text-slate-500 dark:text-slate-400",
            [`${num(l.quantity)} ${unit}`.trim() + " × " + money(l.net_price, 4), vatLabel(l.vat_category, l.vat_rate) && "USt. " + vatLabel(l.vat_category, l.vat_rate)].filter(Boolean).join(" · ")),
          [l.description !== l.name ? l.description : "", l.note, l.period_start || l.period_end ? "Zeitraum: " + period(l.period_start, l.period_end) : ""]
            .filter(Boolean).map((x) => el("p", "mt-0.5 whitespace-pre-line text-xs text-slate-500 dark:text-slate-400", x))));
      }
      body.append(stack);
    }

    // totals (right) next to allowances/charges and VAT notes (left)
    const t = d.totals || {};
    const sums = el("dl", "ml-auto grid w-full max-w-sm grid-cols-[minmax(0,1fr)_auto] gap-x-6 gap-y-1.5 text-sm tabular-nums");
    const sum = (k, v, strong) => {
      if (v === undefined || v === "" || (!strong && +v === 0)) return;
      sums.append(el("dt", strong ? "border-t border-slate-300 pt-2 font-semibold text-slate-900 dark:border-slate-700 dark:text-white" : "text-slate-500 dark:text-slate-400", k),
        el("dd", "text-right " + (strong ? "border-t border-slate-300 pt-2 text-base font-bold text-slate-900 dark:border-slate-700 dark:text-white" : ""), money(v)));
    };
    sum("Summe Positionen", t.lines);
    for (const ac of d.allowances_charges || []) {
      const what = (ac.charge ? "Zuschlag" : "Nachlass") + (ac.reason ? `: ${ac.reason}` : "") + (ac.percent ? ` (${num(ac.percent, 0, 2)} %)` : "");
      sums.append(el("dt", "text-slate-500 dark:text-slate-400", what), el("dd", "text-right", (ac.charge ? "" : "− ") + money(ac.amount)));
    }
    sum("Nettobetrag", t.net);
    for (const v of d.vat || []) {
      sums.append(el("dt", "text-slate-500 dark:text-slate-400", `USt. ${vatLabel(v.category, v.rate)} auf ${money(v.base)}`), el("dd", "text-right", money(v.amount)));
    }
    sum("Gesamtbetrag", t.gross);
    if (t.prepaid && +t.prepaid !== 0) sums.append(el("dt", "text-slate-500 dark:text-slate-400", "Bereits gezahlt"), el("dd", "text-right", "− " + money(t.prepaid)));
    sum("Rundung", t.rounding);
    sum("Zu zahlen", t.due, true);
    const exempt = (d.vat || []).filter((v) => v.exemption_reason).map((v) => el("p", "text-sm text-slate-500 dark:text-slate-400", v.exemption_reason));
    body.append(el("div", "flex flex-col gap-4", sums, exempt));

    // payment, notes, tax details
    const pay = d.payment || {};
    const debit = DEBIT.has(pay.means_code);
    const payment = facts([
      ["Zahlungsart", pay.means_text || MEANS[pay.means_code] || pay.means_code],
      [debit ? "Belastetes Konto" : "IBAN", iban(debit ? pay.debited_iban || pay.iban : pay.iban)],
      ["Kontoinhaber", pay.account_name],
      ["BIC", pay.bic],
      ["Verwendungszweck", pay.reference],
      ["Mandatsreferenz", pay.mandate_id],
      ["Bedingungen", pay.terms],
    ]);
    const seller = d.seller || {}, buyer = d.buyer || {};
    const tax = facts([
      ["USt-IdNr. Absender", seller.vat_id], ["Steuernummer Absender", seller.tax_number],
      ["USt-IdNr. Empfänger", buyer.vat_id],
      ["E-Rechnungsadresse Absender", seller.electronic_address], ["E-Rechnungsadresse Empfänger", buyer.electronic_address],
    ]);
    const grid = el("div", "grid gap-8 border-t border-slate-200 pt-8 sm:grid-cols-2 dark:border-slate-800");
    if (payment) grid.append(el("div", "space-y-2", heading("Zahlung"), payment));
    if (tax) grid.append(el("div", "space-y-2", heading("Steuer und Adressen"), tax));
    if (grid.childElementCount) body.append(grid);

    if (d.notes && d.notes.length) {
      body.append(el("div", "space-y-2 border-t border-slate-200 pt-8 dark:border-slate-800", heading("Hinweise"),
        d.notes.map((n) => el("p", "whitespace-pre-line text-sm leading-relaxed", n))));
    }

    if (d.attachments && d.attachments.length) {
      const list = el("ul", "space-y-2 text-sm");
      for (const a of d.attachments) {
        const name = a.filename || a.id || "Anhang";
        const li = el("li", "flex flex-wrap items-center gap-x-3 gap-y-1",
          el("span", "font-medium text-slate-900 dark:text-white", name),
          a.description && a.description !== name ? el("span", "text-slate-500 dark:text-slate-400", a.description) : "");
        if (a.data) {
          const btn = el("a", "btn-secondary !py-1 !text-xs print:hidden", "Herunterladen");
          btn.href = blobURL(base64Bytes(a.data), safeType(a.mime_type));
          btn.download = name;
          li.append(btn);
        } else if (a.uri && /^https?:\/\//i.test(a.uri)) {
          const link = el("a", "text-brand-600 underline underline-offset-2 dark:text-brand-300", "Link öffnen");
          link.href = a.uri;
          link.rel = "noopener noreferrer";
          link.target = "_blank";
          li.append(link);
        }
        list.append(li);
      }
      body.append(el("div", "space-y-2 border-t border-slate-200 pt-8 dark:border-slate-800", heading("Anhänge"), list));
    }

    const fmt = (src.profile ? src.profile : "") + (d.syntax ? ` (${d.syntax}${src.type === "pdf" ? " in PDF" : ""})` : "");
    body.append(el("p", "border-t border-slate-200 pt-4 text-xs text-slate-500 dark:border-slate-800 dark:text-slate-400",
      `Ansicht der E-Rechnung${fmt.trim() ? " · " + fmt.trim() : ""} · erstellt mit rechnungsprüfer.eu. Maßgeblich ist die XML-Datei.`));
  }

  // Print in the light theme (dark text on white), whatever the page shows;
  // the pages hide everything around the invoice with print:hidden.
  let themeBefore = null;
  const print = () => window.print();
  window.addEventListener("beforeprint", () => {
    themeBefore = document.documentElement.getAttribute("data-theme");
    document.documentElement.setAttribute("data-theme", "light");
  });
  window.addEventListener("afterprint", () => {
    if (themeBefore === null) document.documentElement.removeAttribute("data-theme");
    else document.documentElement.setAttribute("data-theme", themeBefore);
  });

  return { render, print, el, blobURL };
})();
