// rechnungsprüfer.eu – shows an invoice (invoice.Data from the validator as
// JSON) as a document people read: parties, lines, totals, VAT, payment,
// attachments. Used by the XRechnung viewer and the installed app. Everything
// from the invoice is inserted as text, never as HTML. Each value carries its
// field in data-f ("seller.name", "lines.0.amount": the keys of
// invoice.Origins), for the expert view (experten.js).
//
// Texts come from assets/i18n/<lang>.js (keys js.iv.*, generated from
// site/i18n/*.json by tools/gensite); without it (the static, German-only
// XRechnung viewer) the German texts written here are used.
"use strict";

window.InvoiceView = (function () {
  // ---------- texts ----------
  // tr("from", "Von") is the text iv.from of the page's language, or the
  // German one given; {name} is replaced from vars.
  function tr(key, de, vars) {
    const i = self.I18N;
    const s = i && i.messages && Object.prototype.hasOwnProperty.call(i.messages, "iv." + key) ? i.messages["iv." + key] : de;
    return vars ? s.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? String(vars[k]) : m)) : s;
  }
  // entry c of a code list in the page's language (iv.<list>.<code>)
  const coded = (list, name, c) => (Object.prototype.hasOwnProperty.call(list, c) ? tr(`${name}.${c}`, list[c]) : undefined);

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
  // locale for numbers, amounts, dates and country names (de-DE, en-GB)
  let locale = "de-DE";
  const nf = (min, max) => new Intl.NumberFormat(locale, { minimumFractionDigits: min, maximumFractionDigits: max });
  const num = (v, min = 0, max = 4) => (v === undefined || v === "" || isNaN(+v) ? (v || "") : nf(min, max).format(+v));
  function money(v, max = 2) {
    if (v === undefined || v === "") return "";
    if (isNaN(+v)) return v;
    try {
      return new Intl.NumberFormat(locale, { style: "currency", currency, minimumFractionDigits: 2, maximumFractionDigits: max }).format(+v);
    } catch {
      return `${num(v, 2, max)} ${currency}`;
    }
  }
  // German: 31.12.2026; otherwise the locale's medium date (31 Dec 2026)
  function date(d) {
    if (!/^\d{4}-\d{2}-\d{2}$/.test(d || "")) return d || "";
    if (locale.startsWith("de")) return `${d.slice(8, 10)}.${d.slice(5, 7)}.${d.slice(0, 4)}`;
    try {
      return new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeZone: "UTC" }).format(new Date(d + "T00:00:00Z"));
    } catch { return d; }
  }
  const period = (a, b) => (a || b ? `${date(a) || "…"} – ${date(b) || "…"}` : "");
  const rate = (r) => (r === undefined || r === "" ? "" : `${num(r, 0, 2)} %`);
  const iban = (s) => (s || "").replace(/\s+/g, "").replace(/(.{4})(?=.)/g, "$1 ");
  let regionNames = null;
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
  // f wraps a value in a span marked with its field
  const f = (key, v, cls = "") => {
    if (v === null || v === undefined || v === "") return v;
    const e = el("span", cls, v);
    e.dataset.f = key;
    return e;
  };
  const mark = (e, key) => { if (e && key) e.dataset.f = key; return e; };
  const lines = (...parts) => {
    const out = [];
    for (const p of parts.filter(Boolean)) { if (out.length) out.push(el("br")); out.push(p); }
    return out;
  };
  // definition rows [label, value, field]; empty values are left out
  function facts(rows, cls = "") {
    const dl = el("dl", "grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-sm " + cls);
    for (const [k, v, key] of rows) {
      if (!v) continue;
      dl.append(el("dt", "text-slate-500 dark:text-slate-400", k), mark(el("dd", "break-words text-slate-900 dark:text-slate-100", v), key));
    }
    return dl.childElementCount ? dl : null;
  }
  const heading = (t) => el("h3", "text-xs font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400", t);

  // ---------- invoice ----------
  function party(p, title, k) {
    if (!p) return null;
    const trading = p.trading_name && p.trading_name !== p.name ? p.trading_name : "";
    const place = p.postcode || p.city ? el("span", "", f(k + ".postcode", p.postcode), p.postcode && p.city ? " " : "", f(k + ".city", p.city)) : "";
    const box = mark(el("div", "space-y-2",
      heading(title),
      el("p", "leading-relaxed", lines(
        mark(el("strong", "text-slate-900 dark:text-white", p.name || trading || "–"), p.name ? k + ".name" : trading ? k + ".trading_name" : ""),
        p.name ? f(k + ".trading_name", trading) : "", f(k + ".street", p.street), f(k + ".additional_street", p.additional_street), place,
        p.country && p.country !== "DE" ? f(k + ".country", country(p.country)) : "")),
    ), k);
    const contact = facts([
      [tr("contact", "Kontakt"), p.contact_name, k + ".contact_name"], [tr("phone", "Telefon"), p.contact_phone, k + ".contact_phone"], [tr("email", "E-Mail"), p.contact_email, k + ".contact_email"],
    ]);
    if (contact) box.append(contact);
    return box;
  }

  function vatLabel(cat, r) {
    const name = coded(VAT_CATEGORIES, "vat", cat);
    if (cat === "S" || name === undefined) return rate(r) || cat || "";
    return r && +r !== 0 ? `${rate(r)} (${name})` : name;
  }

  function render(doc, d, src) {
    currency = d.currency || "EUR";
    locale = tr("locale", "de-DE");
    regionNames = null;
    try { regionNames = new Intl.DisplayNames([locale], { type: "region" }); } catch { /* old browser */ }
    const unitOf = (u) => coded(UNITS, "unit", u) || u || "";
    while (urls.length) URL.revokeObjectURL(urls.pop());
    doc.replaceChildren();
    const title = coded(TYPES, "type", d.type_code) || (d.type_code ? tr("type_other", "Rechnung (Art {code})", { code: d.type_code }) : tr("invoice", "Rechnung"));

    // head: seller left, document data right
    const head = el("div", "grid gap-8 border-b border-slate-200 p-6 sm:grid-cols-2 sm:p-8 dark:border-slate-800");
    head.append(party(d.seller, tr("from", "Von"), "seller"));
    const meta = el("div", "space-y-3 sm:text-right",
      mark(el("h2", "text-2xl font-bold tracking-tight", title), d.type_code ? "type_code" : ""),
      facts([
        [tr("number", "Nummer"), d.number, "number"],
        [tr("date", "Datum"), date(d.issue_date), "issue_date"],
        [tr("due", "Fällig am"), date(d.due_date), "due_date"],
        [tr("delivery", "Lieferdatum"), date(d.delivery_date), "delivery_date"],
        [tr("period", "Leistungszeitraum"), d.period_start || d.period_end ? el("span", "", f("period_start", date(d.period_start) || "…"), " – ", f("period_end", date(d.period_end) || "…")) : "", ""],
        [tr("buyer_reference", "Leitweg-ID / Käuferreferenz"), d.buyer_reference, "buyer_reference"],
        [tr("order", "Bestellung"), d.order_reference, "order_reference"],
        [tr("contract", "Vertrag"), d.contract_reference, "contract_reference"],
        [tr("project", "Projekt"), d.project_reference, "project_reference"],
        [tr("preceding", "Bezug auf Rechnung"), d.preceding_invoice, "preceding_invoice"],
      ], "sm:ml-auto sm:w-fit sm:text-left"),
    );
    head.append(meta);
    doc.append(head);

    const body = el("div", "space-y-8 p-6 sm:p-8");
    doc.append(body);
    body.append(party(d.buyer, tr("to", "An"), "buyer"));

    // lines
    if (d.lines && d.lines.length) {
      const table = el("table", "w-full min-w-[36rem] text-left text-sm");
      table.append(el("thead", "",
        el("tr", "border-b border-slate-300 text-xs uppercase tracking-wider text-slate-500 dark:border-slate-700 dark:text-slate-400",
          el("th", "py-2 pr-3 font-semibold", tr("col_pos", "Pos.")),
          el("th", "py-2 pr-3 font-semibold", tr("col_name", "Bezeichnung")),
          el("th", "py-2 pr-3 text-right font-semibold", tr("col_quantity", "Menge")),
          el("th", "py-2 pr-3 text-right font-semibold", tr("col_price", "Einzelpreis")),
          el("th", "py-2 pr-3 text-right font-semibold", tr("col_vat", "USt.")),
          el("th", "py-2 text-right font-semibold", tr("col_amount", "Betrag")))));
      const tb = el("tbody");
      d.lines.forEach((l, i) => {
        const k = `lines.${i}.`;
        const desc = el("td", "py-3 pr-3 align-top",
          mark(el("span", "font-medium text-slate-900 dark:text-white", l.name || "–"), l.name ? k + "name" : ""));
        const extra = [[l.description !== l.name ? l.description : "", "description"], [l.note, "note"],
          [l.period_start || l.period_end ? tr("line_period", "Zeitraum: {period}", { period: period(l.period_start, l.period_end) }) : "", l.period_start ? "period_start" : "period_end"],
          [l.seller_id ? tr("line_item_id", "Art.-Nr.: {id}", { id: l.seller_id }) : "", "seller_id"]].filter((x) => x[0]);
        for (const [x, key] of extra) desc.append(mark(el("span", "mt-0.5 block whitespace-pre-line text-xs text-slate-500 dark:text-slate-400", x), k + key));
        const unit = unitOf(l.unit);
        const per = l.price_base && +l.price_base !== 1 ? ` / ${num(l.price_base)} ${unit}` : "";
        tb.append(mark(el("tr", "border-b border-slate-200 dark:border-slate-800",
          mark(el("td", "py-3 pr-3 align-top tabular-nums text-slate-500 dark:text-slate-400", l.id), k + "id"),
          desc,
          mark(el("td", "whitespace-nowrap py-3 pr-3 text-right align-top tabular-nums", `${num(l.quantity)} ${unit}`.trim()), k + "quantity"),
          mark(el("td", "whitespace-nowrap py-3 pr-3 text-right align-top tabular-nums", money(l.net_price, 4) + per), k + "net_price"),
          mark(el("td", "whitespace-nowrap py-3 pr-3 text-right align-top tabular-nums", vatLabel(l.vat_category, l.vat_rate)), k + (l.vat_rate ? "vat_rate" : "vat_category")),
          mark(el("td", "whitespace-nowrap py-3 text-right align-top font-medium tabular-nums text-slate-900 dark:text-white", money(l.amount)), k + "amount")), k.slice(0, -1)));
      });
      table.append(tb);
      body.append(el("div", "hidden overflow-x-auto sm:block print:block", table));
      // narrow screens: one block per position instead of a wide table
      const stack = el("ul", "divide-y divide-slate-200 border-y border-slate-200 sm:hidden print:hidden dark:divide-slate-800 dark:border-slate-800");
      d.lines.forEach((l, i) => {
        const unit = unitOf(l.unit);
        stack.append(mark(el("li", "py-3 text-sm",
          el("div", "flex justify-between gap-4",
            mark(el("span", "font-medium text-slate-900 dark:text-white", l.name || "–"), l.name ? `lines.${i}.name` : ""),
            mark(el("span", "whitespace-nowrap font-medium tabular-nums text-slate-900 dark:text-white", money(l.amount)), `lines.${i}.amount`)),
          el("div", "mt-0.5 text-xs text-slate-500 dark:text-slate-400",
            [`${num(l.quantity)} ${unit}`.trim() + " × " + money(l.net_price, 4), vatLabel(l.vat_category, l.vat_rate) && tr("line_vat", "USt. {vat}", { vat: vatLabel(l.vat_category, l.vat_rate) })].filter(Boolean).join(" · ")),
          [l.description !== l.name ? l.description : "", l.note, l.period_start || l.period_end ? tr("line_period", "Zeitraum: {period}", { period: period(l.period_start, l.period_end) }) : ""]
            .filter(Boolean).map((x) => el("p", "mt-0.5 whitespace-pre-line text-xs text-slate-500 dark:text-slate-400", x))), `lines.${i}`));
      });
      body.append(stack);
    }

    // totals (right) next to allowances/charges and VAT notes (left)
    const t = d.totals || {};
    const sums = el("dl", "ml-auto grid w-full max-w-sm grid-cols-[minmax(0,1fr)_auto] gap-x-6 gap-y-1.5 text-sm tabular-nums");
    const sum = (k, v, key, strong) => {
      if (v === undefined || v === "" || (!strong && +v === 0)) return;
      sums.append(el("dt", strong ? "border-t border-slate-300 pt-2 font-semibold text-slate-900 dark:border-slate-700 dark:text-white" : "text-slate-500 dark:text-slate-400", k),
        mark(el("dd", "text-right " + (strong ? "border-t border-slate-300 pt-2 text-base font-bold text-slate-900 dark:border-slate-700 dark:text-white" : ""), money(v)), key));
    };
    sum(tr("sum_lines", "Summe Positionen"), t.lines, "totals.lines");
    (d.allowances_charges || []).forEach((ac, i) => {
      const k = `allowances_charges.${i}`;
      const what = (ac.charge ? tr("charge", "Zuschlag") : tr("allowance", "Nachlass")) + (ac.reason ? `: ${ac.reason}` : "") + (ac.percent ? ` (${num(ac.percent, 0, 2)} %)` : "");
      sums.append(mark(el("dt", "text-slate-500 dark:text-slate-400", what), ac.reason ? k + ".reason" : k), mark(el("dd", "text-right", (ac.charge ? "" : "− ") + money(ac.amount)), k + ".amount"));
    });
    sum(tr("sum_net", "Nettobetrag"), t.net, "totals.net");
    (d.vat || []).forEach((v, i) => {
      sums.append(mark(el("dt", "text-slate-500 dark:text-slate-400", tr("vat_on", "USt. {vat} auf ", { vat: vatLabel(v.category, v.rate) }), f(`vat.${i}.base`, money(v.base))), `vat.${i}`), mark(el("dd", "text-right", money(v.amount)), `vat.${i}.amount`));
    });
    sum(tr("sum_gross", "Gesamtbetrag"), t.gross, "totals.gross");
    if (t.prepaid && +t.prepaid !== 0) sums.append(el("dt", "text-slate-500 dark:text-slate-400", tr("prepaid", "Bereits gezahlt")), mark(el("dd", "text-right", "− " + money(t.prepaid)), "totals.prepaid"));
    sum(tr("rounding", "Rundung"), t.rounding, "totals.rounding");
    sum(tr("due_amount", "Zu zahlen"), t.due, "totals.due", true);
    const exempt = (d.vat || []).map((v, i) => v.exemption_reason && mark(el("p", "text-sm text-slate-500 dark:text-slate-400", v.exemption_reason), `vat.${i}.exemption_reason`)).filter(Boolean);
    body.append(el("div", "flex flex-col gap-4", sums, exempt));

    // payment, notes, tax details
    const pay = d.payment || {};
    const debit = DEBIT.has(pay.means_code);
    const payment = facts([
      [tr("pay_means", "Zahlungsart"), pay.means_text || coded(MEANS, "means", pay.means_code) || pay.means_code, pay.means_text ? "payment.means_text" : "payment.means_code"],
      [debit ? tr("pay_debited", "Belastetes Konto") : "IBAN", iban(debit ? pay.debited_iban || pay.iban : pay.iban), debit && pay.debited_iban ? "payment.debited_iban" : "payment.iban"],
      [tr("pay_holder", "Kontoinhaber"), pay.account_name, "payment.account_name"],
      ["BIC", pay.bic, "payment.bic"],
      [tr("pay_reference", "Verwendungszweck"), pay.reference, "payment.reference"],
      [tr("pay_mandate", "Mandatsreferenz"), pay.mandate_id, "payment.mandate_id"],
      [tr("pay_terms", "Bedingungen"), pay.terms, "payment.terms"],
    ]);
    const seller = d.seller || {}, buyer = d.buyer || {};
    const tax = facts([
      [tr("tax_seller_vat", "USt-IdNr. Absender"), seller.vat_id, "seller.vat_id"], [tr("tax_seller_number", "Steuernummer Absender"), seller.tax_number, "seller.tax_number"],
      [tr("tax_buyer_vat", "USt-IdNr. Empfänger"), buyer.vat_id, "buyer.vat_id"],
      [tr("tax_seller_address", "E-Rechnungsadresse Absender"), seller.electronic_address, "seller.electronic_address"], [tr("tax_buyer_address", "E-Rechnungsadresse Empfänger"), buyer.electronic_address, "buyer.electronic_address"],
    ]);
    const grid = el("div", "grid gap-8 border-t border-slate-200 pt-8 sm:grid-cols-2 dark:border-slate-800");
    if (payment) grid.append(el("div", "space-y-2", heading(tr("h_payment", "Zahlung")), payment));
    if (tax) grid.append(el("div", "space-y-2", heading(tr("h_tax", "Steuer und Adressen")), tax));
    if (grid.childElementCount) body.append(grid);

    if (d.notes && d.notes.length) {
      body.append(el("div", "space-y-2 border-t border-slate-200 pt-8 dark:border-slate-800", heading(tr("h_notes", "Hinweise")),
        d.notes.map((n, i) => mark(el("p", "whitespace-pre-line text-sm leading-relaxed", n), `notes.${i}`))));
    }

    if (d.attachments && d.attachments.length) {
      const list = el("ul", "space-y-2 text-sm");
      d.attachments.forEach((a, i) => {
        const name = a.filename || a.id || tr("attachment", "Anhang");
        const k = `attachments.${i}`;
        const li = mark(el("li", "flex flex-wrap items-center gap-x-3 gap-y-1",
          mark(el("span", "font-medium text-slate-900 dark:text-white", name), a.filename && a.data ? k + ".data" : a.id ? k + ".id" : ""),
          a.description && a.description !== name ? f(k + ".description", a.description, "text-slate-500 dark:text-slate-400") : ""), k);
        if (a.data) {
          const btn = el("a", "btn-secondary !py-1 !text-xs print:hidden", tr("download", "Herunterladen"));
          btn.href = blobURL(base64Bytes(a.data), safeType(a.mime_type));
          btn.download = name;
          li.append(btn);
        } else if (a.uri && /^https?:\/\//i.test(a.uri)) {
          const link = el("a", "text-brand-600 underline underline-offset-2 dark:text-brand-300", tr("open_link", "Link öffnen"));
          link.href = a.uri;
          link.rel = "noopener noreferrer";
          link.target = "_blank";
          li.append(link);
        }
        list.append(li);
      });
      body.append(el("div", "space-y-2 border-t border-slate-200 pt-8 dark:border-slate-800", heading(tr("h_attachments", "Anhänge")), list));
    }

    const fmt = (src.profile ? src.profile : "") + (d.syntax ? ` (${d.syntax}${src.type === "pdf" ? tr("in_pdf", " in PDF") : ""})` : "");
    body.append(el("p", "border-t border-slate-200 pt-4 text-xs text-slate-500 dark:border-slate-800 dark:text-slate-400",
      tr("footer", "Ansicht der E-Rechnung{format} · erstellt mit rechnungsprüfer.eu. Maßgeblich ist die XML-Datei.", { format: fmt.trim() ? " · " + fmt.trim() : "" })));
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
