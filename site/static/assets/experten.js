// rechnungsprüfer.eu – expert view of the XRechnung viewer and the app: the
// rendered invoice next to its source XML, linked both ways. Hover or focus
// a field of the invoice and its element is marked in the XML; click a line
// of the XML (or Enter) and its field is marked in the invoice. Errors and
// warnings of the validation are placed on their lines and fields.
// Loaded only when the switch "Expertenansicht" is on. Input is the expert
// part of the validator's result (invoice.Expert as JSON): source XML,
// origin of every field (line, end line, path, BT) and the findings.
// Everything from the invoice is inserted as text, never as HTML.
//
// Texts come from assets/i18n/<lang>.js (keys js.xv.*, generated from
// site/i18n/*.json by tools/gensite); without it (the static, German-only
// XRechnung viewer) the German texts written here are used.
"use strict";

window.Experten = (function () {
  const { el } = window.InvoiceView;

  // tr("lines", "{n} Zeilen", {n}) is the text xv.lines of the page's
  // language, or the German one given; {name} is replaced from vars.
  function tr(key, de, vars) {
    const i = self.I18N;
    const s = i && i.messages && Object.prototype.hasOwnProperty.call(i.messages, "xv." + key) ? i.messages["xv." + key] : de;
    return vars ? s.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? String(vars[k]) : m)) : s;
  }
  const locale = (self.I18N && self.I18N.messages && self.I18N.messages["iv.locale"]) || "de-DE";
  const german = locale.startsWith("de");

  // German names of the business terms, as the error code pages and the
  // invoice view call them. Terms without one fall back to the label the
  // invoice view shows next to the value.
  // Only German pages use them; elsewhere the view's own label is shown.
  const NAMES = {
    "BT-1": "Rechnungsnummer", "BT-2": "Rechnungsdatum", "BT-3": "Rechnungsart", "BT-5": "Rechnungswährung",
    "BT-9": "Fälligkeitsdatum", "BT-10": "Käuferreferenz oder Leitweg-ID", "BT-12": "Vertragsreferenz",
    "BT-20": "Zahlungsbedingungen", "BT-25": "Nummer der vorherigen Rechnung",
    "BT-27": "Name des Verkäufers", "BT-31": "Umsatzsteuer-ID des Verkäufers", "BT-32": "Steuernummer",
    "BT-34": "Elektronische Adresse des Verkäufers", "BT-37": "Ort des Verkäufers", "BT-38": "Postleitzahl des Verkäufers",
    "BT-40": "Ländercode des Verkäufers", "BT-41": "Ansprechpartner des Verkäufers", "BT-42": "Telefonnummer des Verkäufers",
    "BT-43": "E-Mail-Adresse des Verkäufers", "BT-44": "Name des Käufers", "BT-48": "Umsatzsteuer-ID des Käufers",
    "BT-49": "Elektronische Adresse des Käufers", "BT-52": "Ort des Käufers", "BT-53": "Postleitzahl des Käufers",
    "BT-55": "Ländercode des Käufers", "BT-56": "Ansprechpartner des Käufers", "BT-72": "Lieferdatum",
    "BT-73": "Beginn des Rechnungszeitraums", "BT-74": "Ende des Rechnungszeitraums",
    "BT-81": "Code der Zahlungsart", "BT-82": "Text der Zahlungsart", "BT-83": "Verwendungszweck",
    "BT-84": "IBAN des Zahlungsempfängers", "BT-89": "Mandatsreferenz", "BT-91": "IBAN des Zahlers",
    "BT-92": "Betrag des Nachlasses", "BT-95": "Steuerkategorie des Nachlasses", "BT-97": "Grund des Nachlasses",
    "BT-99": "Betrag des Zuschlags", "BT-102": "Steuerkategorie des Zuschlags", "BT-104": "Grund des Zuschlags",
    "BT-106": "Summe der Positionen", "BT-107": "Summe der Nachlässe", "BT-108": "Summe der Zuschläge",
    "BT-109": "Gesamtbetrag ohne Umsatzsteuer", "BT-110": "Umsatzsteuer gesamt", "BT-112": "Gesamtbetrag mit Umsatzsteuer",
    "BT-113": "Bereits gezahlt", "BT-114": "Rundungsbetrag", "BT-115": "Zahlbetrag",
    "BT-116": "Bemessungsgrundlage", "BT-117": "Steuerbetrag in der Steueraufschlüsselung",
    "BT-118": "Steuerkategorie in der Steueraufschlüsselung", "BT-119": "Steuersatz in der Steueraufschlüsselung",
    "BT-122": "Referenz des Zusatzdokuments", "BT-124": "Externer Dokumentenverweis", "BT-125": "Eingebetteter Anhang",
    "BT-126": "Positionsnummer", "BT-129": "Menge der Position", "BT-130": "Mengeneinheit der Position",
    "BT-131": "Nettobetrag der Position", "BT-134": "Beginn des Positionszeitraums", "BT-135": "Ende des Positionszeitraums",
    "BT-146": "Nettopreis der Position", "BT-149": "Basismenge des Preises", "BT-151": "Steuerkategorie der Position",
    "BT-153": "Artikelbezeichnung", "BT-155": "Artikelnummer des Verkäufers",
    "BG-4": "Verkäufer", "BG-7": "Käufer", "BG-20": "Nachlass auf Dokumentebene", "BG-21": "Zuschlag auf Dokumentebene",
    "BG-23": "Steueraufschlüsselung", "BG-24": "Zusatzdokument", "BG-25": "Rechnungsposition",
  };
  const LEVEL = { error: tr("error", "Fehler"), warning: tr("warning", "Warnung") };
  const btName = (bt) => (german && bt ? NAMES[bt] : undefined);

  // ---------- XML: tokens, lines ----------
  // Token classes: t tag, a attribute name, v attribute value, c comment,
  // p processing instruction / doctype, d CDATA, x text, b long Base64 text.
  const B64 = /^[A-Za-z0-9+/=\s]+$/;
  function tokenize(xml) {
    const segs = [];
    const push = (c, s) => { if (s) segs.push([c, s]); };
    const n = xml.length;
    let i = 0;
    const until = (end, from) => { const j = xml.indexOf(end, from); return j < 0 ? n : j + end.length; };
    const name = /[^\s=/>]+/y, space = /\s+/y;
    while (i < n) {
      if (xml[i] !== "<") {
        let j = xml.indexOf("<", i);
        if (j < 0) j = n;
        const t = xml.slice(i, j);
        push(t.length > 200 && B64.test(t) ? "b" : "x", t);
        i = j;
      } else if (xml.startsWith("<!--", i)) {
        const j = until("-->", i + 4); push("c", xml.slice(i, j)); i = j;
      } else if (xml.startsWith("<![CDATA[", i)) {
        const j = until("]]>", i + 9); push("d", xml.slice(i, j)); i = j;
      } else if (xml.startsWith("<?", i) || xml.startsWith("<!", i)) {
        const j = until(xml[i + 1] === "?" ? "?>" : ">", i + 2); push("p", xml.slice(i, j)); i = j;
      } else {
        // start or end tag with attributes
        let j = i + (xml[i + 1] === "/" ? 2 : 1);
        name.lastIndex = j;
        if (name.test(xml)) j = name.lastIndex;
        push("t", xml.slice(i, j));
        i = j;
        while (i < n && xml[i] !== ">" && !xml.startsWith("/>", i)) {
          space.lastIndex = i;
          if (space.test(xml)) { push("x", xml.slice(i, space.lastIndex)); i = space.lastIndex; continue; }
          if (xml[i] === "=") { push("t", "="); i++; continue; }
          if (xml[i] === '"' || xml[i] === "'") {
            const end = xml.indexOf(xml[i], i + 1);
            const k = end < 0 ? n : end + 1;
            push("v", xml.slice(i, k)); i = k; continue;
          }
          name.lastIndex = i;
          if (name.test(xml)) { push("a", xml.slice(i, name.lastIndex)); i = name.lastIndex; continue; }
          push("x", xml[i]); i++;
        }
        const close = xml.startsWith("/>", i) ? "/>" : xml[i] === ">" ? ">" : "";
        push("t", close);
        i += close.length || (i < n ? 1 : 0);
      }
    }
    // split into lines
    const lines = [[]];
    for (const [c, s] of segs) {
      const parts = s.split("\n");
      parts.forEach((p, k) => {
        if (k > 0) lines.push([]);
        p = p.replace(/\r$/, "");
        if (p) lines[lines.length - 1].push([c, p]);
      });
    }
    return lines;
  }
  // a line that is only Base64 (part of an attachment)
  const isB64Line = (segs) => segs.length > 0 && segs.every(([c, s]) => c === "b" || !s.trim()) && segs.some(([c]) => c === "b");

  // ---------- state ----------
  let cur = null; // { wrap, doc, pane, code, cleanup }
  let text = (f) => f.text; // message of a finding

  const fmt = (n) => new Intl.NumberFormat(locale).format(n);

  function detach() {
    if (!cur) return;
    hideTip();
    cur.cleanup();
    cur.wrap.replaceWith(cur.doc);
    cur = null;
  }

  // attach shows the source XML next to doc (the rendered invoice).
  // opts.titles: German titles of the error codes (fehlercodes/titel.json),
  // used on German pages only.
  function attach(doc, ex, opts = {}) {
    detach();
    ensureTip();
    text = (f) => (german && f.code && opts.titles && opts.titles[f.code]) || f.text;
    const origins = ex.origins || {};
    const findings = (ex.findings || []).filter((f) => f.line > 0);
    const xmlLines = tokenize(ex.xml || "");

    // ---- layout: invoice left, XML right (stacked below 56rem) ----
    const wrap = el("div", "@container print:contents");
    // Side by side, the view has the height of the window and each column
    // scrolls on its own: marking a field or line never moves the page, so
    // the line or field under the pointer stays where it is.
    const grid = el("div", "grid items-start gap-4 @4xl:h-[calc(100vh-2rem)] @4xl:grid-cols-2 @4xl:items-stretch print:block print:h-auto");
    const left = el("div", "xv-left min-w-0 @4xl:h-full @4xl:overflow-y-auto @4xl:rounded-2xl print:h-auto print:overflow-visible");
    doc.replaceWith(wrap);
    wrap.append(grid);
    grid.append(left);
    left.append(doc);

    const HINT = tr("hint", "Feld in der Rechnung berühren oder XML-Zeile anklicken. Tastatur: Tab in die Rechnung, Pfeiltasten wechseln das Feld.");
    const status = el("p", "xv-status", HINT);
    status.setAttribute("role", "status");
    status.setAttribute("aria-live", "polite");
    const code = el("div", "xv-code");
    code.id = "xv-code";
    code.tabIndex = 0;
    code.setAttribute("role", "listbox");
    code.setAttribute("aria-label", tr("code_label", "Quell-XML der Rechnung, eine Zeile je Eintrag. Pfeiltasten wählen eine Zeile, Eingabetaste blendet eingeklapptes Base64 ein oder markiert das Feld der Zeile in der Rechnung."));
    const pane = el("section", "xv-pane @4xl:h-full @4xl:max-h-none print:hidden");
    pane.setAttribute("aria-label", tr("source", "Quell-XML"));
    pane.append(el("div", "flex flex-wrap items-baseline justify-between gap-2 border-b border-slate-200 px-4 py-3 dark:border-slate-800",
      el("h2", "text-sm font-semibold", tr("source", "Quell-XML")),
      el("span", "text-xs text-slate-500 dark:text-slate-400", tr("lines_n", "{n} Zeilen", { n: fmt(xmlLines.length) }))));

    // ---- findings ----
    const byLine = new Map(); // line → findings
    for (const f of findings) {
      if (!byLine.has(f.line)) byLine.set(f.line, []);
      byLine.get(f.line).push(f);
    }
    if (findings.length) {
      const list = el("ul", "xv-findings");
      findings.forEach((f) => {
        const li = el("li", "flex gap-2");
        li.append(el("span", f.level === "error" ? "xv-badge-err" : "xv-badge-warn", LEVEL[f.level] || f.level));
        const body = el("span", "min-w-0 flex-1");
        if (f.code && /\d/.test(f.code)) {
          const a = el("a", "font-mono font-medium underline underline-offset-2", f.code);
          a.href = `/fehlercodes/${encodeURIComponent(f.code)}.html`;
          a.target = "_blank";
          a.rel = "noopener";
          body.append(a, " ");
        } else if (f.code) body.append(el("span", "font-mono", f.code), " ");
        body.append(text(f));
        const jump = el("button", "xv-jump", tr("line", "Zeile {n}", { n: f.line }));
        jump.type = "button";
        jump.setAttribute("aria-label", f.bt ? tr("jump_field", "Zur Zeile {n} springen, Feld {bt}", { n: f.line, bt: f.bt }) : tr("jump", "Zur Zeile {n} springen", { n: f.line }));
        jump.addEventListener("click", () => { selectLine(f.line, true, f); code.focus({ preventScroll: true }); });
        li.append(body, jump);
        list.append(li);
      });
      const n = findings.length;
      const det = el("details", "border-b border-slate-200 px-4 py-2 text-sm dark:border-slate-800",
        el("summary", "cursor-pointer font-medium", n === 1 ? tr("findings_1", "1 Meldung im XML") : tr("findings_n", "{n} Meldungen im XML", { n })), list);
      det.open = n <= 5;
      pane.append(det);
    }
    // ---- search in the XML ----
    // The rows are built in blocks as they come into view, so the browser's
    // own search (Ctrl+F) finds only lines already built; this one searches
    // the source, builds the block of a hit and selects its line.
    const findBar = el("div", "xv-find");
    findBar.setAttribute("role", "search");
    const q = el("input", "xv-find-input");
    q.type = "search";
    q.id = "xv-find";
    q.placeholder = tr("find", "Im XML suchen");
    q.setAttribute("aria-label", tr("find_label", "Im Quell-XML suchen. Eingabetaste: nächster Treffer, Umschalt+Eingabetaste: vorheriger."));
    q.setAttribute("aria-controls", "xv-code");
    q.autocomplete = "off";
    q.spellcheck = false;
    const count = el("span", "xv-find-count");
    count.setAttribute("aria-live", "polite");
    const stepBtn = (sym, name, dir) => {
      const b = el("button", "xv-find-btn", sym);
      b.type = "button";
      b.setAttribute("aria-label", name);
      b.title = name;
      b.addEventListener("click", () => findStep(dir));
      return b;
    };
    findBar.append(q, count, stepBtn("↑", tr("find_prev", "Vorheriger Treffer"), -1), stepBtn("↓", tr("find_next", "Nächster Treffer"), 1));
    let lineText = null, hits = [], hit = -1, findTimer = 0;
    function findRun() {
      const needle = q.value.trim().toLowerCase();
      hits = [];
      hit = -1;
      if (!needle) { count.textContent = ""; return; }
      lineText = lineText || xmlLines.map((segs) => segs.map(([, t]) => t).join("").toLowerCase());
      lineText.forEach((t, i) => { if (t.includes(needle)) hits.push(i + 1); });
      if (!hits.length) { count.textContent = tr("find_none", "Keine Treffer"); return; }
      // the first hit from the chosen line on
      const from = active || 1;
      hit = Math.max(0, hits.findIndex((l) => l >= from));
      findShow();
    }
    function findShow() {
      const line = hits[hit];
      count.textContent = tr("find_count", "{i} von {n}", { i: fmt(hit + 1), n: fmt(hits.length) });
      setActive(line);
      const r = rowAt(line);
      if (r) code.scrollTop = Math.max(0, r.offsetTop - code.clientHeight / 3);
    }
    function findStep(dir) {
      if (q.value.trim() && hit < 0 && !hits.length) findRun();
      if (!hits.length) return;
      hit = (hit + dir + hits.length) % hits.length;
      findShow();
    }
    q.addEventListener("input", () => {
      clearTimeout(findTimer);
      findTimer = setTimeout(findRun, 150);
    });
    q.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        clearTimeout(findTimer);
        if (hit < 0) findRun();
        else findStep(e.shiftKey ? -1 : 1);
      } else if (e.key === "Escape" && q.value) {
        e.preventDefault();
        q.value = "";
        findRun();
      }
    });
    // Ctrl+F (Cmd+F) inside the expert view goes to this search
    const onFindKey = (e) => {
      if ((e.ctrlKey || e.metaKey) && !e.altKey && e.key.toLowerCase() === "f") {
        e.preventDefault();
        q.focus();
        q.select();
      }
    };
    wrap.addEventListener("keydown", onFindKey);
    pane.append(findBar, status, code);
    grid.append(pane);

    // ---- XML rows (long Base64 runs collapsed) ----
    // Expanders are spans, not buttons: the rows are options of a listbox,
    // which must not hold controls; Enter on the row expands instead.
    const rows = []; // line (1-based) → row element
    const more = (label, onOpen) => {
      const m = el("span", "xv-more", label);
      m.addEventListener("click", (e) => { e.stopPropagation(); onOpen(m); });
      return m;
    };
    function srcSpan(segs) {
      const s = el("span", "xv-src");
      for (const [c, t] of segs) {
        if (c === "b" && t.trim().length > 120) {
          s.append(el("span", "xml-b", t.slice(0, 60)),
            more(tr("b64_more", "… {n} weitere Zeichen Base64 einblenden", { n: fmt(t.length - 60) }), (m) => m.replaceWith(t.slice(60))));
        } else s.append(el("span", "xml-" + c, t));
      }
      return s;
    }
    function option(r, line) {
      r.id = "xv-l-" + line;
      r.dataset.line = line;
      r.setAttribute("role", "option");
      r.setAttribute("aria-selected", "false");
      return r;
    }
    function row(line, segs) {
      const r = option(el("div", "xv-row", el("span", "xv-ln", String(line)), srcSpan(segs)), line);
      const fs = byLine.get(line);
      if (fs) {
        r.classList.add(fs.some((f) => f.level === "error") ? "xv-err" : "xv-warn");
        r.append(el("span", "sr-only", " – " + fs.map((f) => `${LEVEL[f.level] || f.level} ${f.code || ""}: ${text(f)}`).join("; ")));
        r.title = fs.map((f) => `${f.code ? f.code + ": " : ""}${text(f)}`).join("\n");
      }
      rows[line] = r;
      return r;
    }
    // a run of at least 3 Base64 lines becomes one row; its number column
    // shows the first line, the range is in the label (fits on phones too)
    function fold(from, to) {
      const segsRange = xmlLines.slice(from - 1, to);
      const chars = segsRange.reduce((a, l) => a + l.reduce((b, [, t]) => b + t.trim().length, 0), 0);
      const r = option(el("div", "xv-row xv-fold", el("span", "xv-ln", String(from)), el("span", "xv-src",
        more(tr("b64_fold", "Zeilen {from}–{to}: Base64-Anhang, {n} Zeichen – einblenden", { from, to, n: fmt(chars) }), () => {
          const f2 = document.createDocumentFragment();
          segsRange.forEach((segs, k) => f2.append(row(from + k, segs)));
          r.replaceWith(f2);
        }))), from);
      r.dataset.to = to;
      for (let k = from; k <= to; k++) rows[k] = r;
      return r;
    }
    const items = []; // [from, to]: a line, or a run of Base64 lines
    for (let i = 0; i < xmlLines.length; i++) {
      let j = i;
      while (j < xmlLines.length && isB64Line(xmlLines[j])) j++;
      if (j - i >= 3) { items.push([i + 1, j]); i = j - 1; } else items.push([i + 1, i + 1]);
    }
    // Rows are built in blocks as they come near the visible part of the
    // pane: an invoice with thousands of lines has a hundred thousand XML
    // lines, far too many elements to build at once. Until then a block is
    // an empty box of about its height.
    const BLOCK = 250, ROW_PX = 20;
    const blocks = [], blockOf = [], boxes = new Map(); // blockOf: line → block; boxes: box → block
    for (let k = 0; k < items.length; k += BLOCK) {
      const its = items.slice(k, k + BLOCK);
      const box = el("div");
      const blk = { its, box, built: false };
      box.style.height = its.length * ROW_PX + "px";
      for (const [from, to] of its) for (let l = from; l <= to; l++) blockOf[l] = blk;
      blocks.push(blk);
      boxes.set(box, blk);
      code.append(box);
    }
    let seen = null;
    function build(blk) {
      if (!blk || blk.built) return;
      blk.built = true;
      if (seen) seen.unobserve(blk.box);
      const frag = document.createDocumentFragment();
      for (const [from, to] of blk.its) frag.append(from === to ? row(from, xmlLines[from - 1]) : fold(from, to));
      blk.box.replaceChildren(frag);
      blk.box.style.height = "";
    }
    if (items.length <= 4 * BLOCK) blocks.forEach(build);
    else {
      seen = new IntersectionObserver((entries) => {
        for (const e of entries) if (e.isIntersecting) build(boxes.get(e.target));
      }, { root: code, rootMargin: "1200px 0px" });
      for (const b of blocks) seen.observe(b.box);
    }
    const rowAt = (line) => {
      build(blockOf[line]);
      return rows[line] && rows[line].isConnected ? rows[line] : document.getElementById("xv-l-" + line) || rows[line];
    };

    // ---- invoice fields ----
    // the view does not change while attached: its fields are indexed once
    const byKey = new Map();
    for (const e of doc.querySelectorAll("[data-f]")) {
      if (!byKey.has(e.dataset.f)) byKey.set(e.dataset.f, []);
      byKey.get(e.dataset.f).push(e);
    }
    const fieldEls = (key) => byKey.get(key) || [];
    const visible = (e) => e.offsetParent !== null || e.getClientRects().length > 0;
    // the first field of a finding that the view shows
    const findingKey = (f) => (f.fields || []).find((k) => fieldEls(k).some(visible));
    // Which fields are shown depends on the layout (table or list of lines)
    // and the invoice may still be hidden (app: other tab), so the fields are
    // set up again whenever the invoice changes size.
    const fieldFindings = new Map(); // key → findings on that field
    // keepSelection: a new layout keeps the field chosen from the XML
    function unmarkFields(keepSelection) {
      for (const e of doc.querySelectorAll(".xv-f")) {
        e.classList.remove("xv-f", "xv-f-err", "xv-f-warn", "xv-on");
        if (!keepSelection) e.classList.remove("xv-sel");
        if (e.getAttribute("aria-describedby") === "xv-tip") { e.removeAttribute("tabindex"); e.removeAttribute("aria-describedby"); }
      }
    }
    // Keyboard: the fields are one tab stop; the arrow keys move between
    // them (roving tabindex), so Tab still reaches the XML in one step.
    let stops = [], stop = null;
    function rove(e) {
      if (stop && stop !== e) stop.tabIndex = -1;
      stop = e;
      e.tabIndex = 0;
    }
    function markFields() {
      unmarkFields(true);
      stops = [];
      for (const [key, els] of byKey) {
        const o = origins[key];
        if (!o) continue;
        for (const e of els) {
          e.classList.add("xv-f");
          if (!/^BG-/.test(o.bt || "") && !e.matches("a, button, input") && visible(e)) {
            e.tabIndex = -1;
            e.setAttribute("aria-describedby", "xv-tip");
            stops.push(e);
          }
        }
      }
      stops.sort((a, b) => (a.compareDocumentPosition(b) & Node.DOCUMENT_POSITION_FOLLOWING ? -1 : 1));
      if (!stops.includes(stop)) stop = stops[0] || null;
      if (stop) rove(stop);
      // findings on fields: the first field of a finding that the view shows
      fieldFindings.clear();
      for (const f of findings) {
        const key = findingKey(f);
        if (!key) continue;
        if (!fieldFindings.has(key)) fieldFindings.set(key, []);
        fieldFindings.get(key).push(f);
        for (const e of fieldEls(key)) e.classList.add(f.level === "error" ? "xv-f-err" : "xv-f-warn");
      }
    }
    markFields();
    let sizeFrame = 0, lastWidth = doc.offsetWidth;
    const resized = new ResizeObserver(() => {
      if (doc.offsetWidth === lastWidth || sizeFrame) return;
      sizeFrame = requestAnimationFrame(() => { sizeFrame = 0; lastWidth = doc.offsetWidth; markFields(); });
    });
    resized.observe(doc);

    function label(key, e) {
      const o = origins[key] || {};
      if (btName(o.bt)) return btName(o.bt);
      // the label the view shows: <dt> before a <dd>, column head of a cell
      const dd = e && e.closest("dd");
      if (dd && dd.previousElementSibling) return dd.previousElementSibling.textContent;
      const td = e && e.closest("td");
      if (td) {
        const th = td.closest("table").querySelectorAll("thead th")[td.cellIndex];
        if (th) return th.textContent;
      }
      return "";
    }
    function describe(key, e) {
      const o = origins[key];
      const name = label(key, e);
      const lines = o.end_line > o.line ? tr("lines_range", "Zeilen {from}–{to}", { from: o.line, to: o.end_line }) : tr("line", "Zeile {n}", { n: o.line });
      return { title: [o.bt, name].filter(Boolean).join(" · "), lines, path: o.path, findings: fieldFindings.get(key) || [] };
    }

    // ---- marking ----
    let marked = [], selected = [], active = 0, on = null;
    function markLines(from, to, cls) {
      const out = [];
      const last = Math.min(to, from + 400); // a whole party or line, not the whole file
      for (let l = from; l <= last; l++) {
        const r = rowAt(l);
        if (r && !out.includes(r)) { r.classList.add(cls); out.push(r); }
      }
      return out;
    }
    function scrollCode(line) {
      const r = rowAt(line);
      if (!r) return;
      const top = r.offsetTop, h = code.clientHeight;
      if (top < code.scrollTop + 8 || top > code.scrollTop + h - 40) code.scrollTop = Math.max(0, top - h / 3);
    }
    function showField(key, e) {
      const o = origins[key];
      if (!o) return;
      for (const r of marked) r.classList.remove("xv-hl");
      marked = markLines(o.line, o.end_line, "xv-hl");
      if (on) on.classList.remove("xv-on");
      on = e;
      e.classList.add("xv-on");
      scrollCode(o.line);
      showTip(e, describe(key, e));
    }
    function clearField() {
      for (const r of marked) r.classList.remove("xv-hl");
      marked = [];
      if (on) on.classList.remove("xv-on");
      on = null;
      hideTip();
    }

    // XML line → field: the field of a finding there (the line of a finding
    // may be a container such as the totals), else the smallest field
    // spanning the line that the view shows (groups last).
    function fieldAt(line, finding) {
      const fs = finding ? [finding] : byLine.get(line) || [];
      for (const f of fs) {
        const k = findingKey(f);
        if (k) return { key: k };
      }
      const keys = Object.keys(origins).filter((k) => origins[k].line <= line && line <= origins[k].end_line);
      const span = (k) => origins[k].end_line - origins[k].line;
      keys.sort((a, b) => span(a) - span(b) || a.localeCompare(b));
      const shown = keys.filter((k) => fieldEls(k).some(visible));
      return { key: shown[0], hidden: keys[0] };
    }
    function setActive(line) {
      const r = rowAt(line);
      if (!r) return;
      const prev = rowAt(active);
      if (prev) { prev.classList.remove("xv-active"); prev.setAttribute("aria-selected", "false"); }
      active = +r.dataset.line;
      r.classList.add("xv-active");
      r.setAttribute("aria-selected", "true");
      code.setAttribute("aria-activedescendant", r.id);
      scrollCode(active);
    }
    // reveal scrolls the invoice column to e; the page only when the columns
    // are stacked (narrow screens), never scrollIntoView (it moves every
    // scrollable ancestor, the page included).
    function reveal(e, smooth) {
      const behavior = smooth ? "smooth" : "auto";
      const b = e.getBoundingClientRect();
      if (left.scrollHeight > left.clientHeight + 1 && getComputedStyle(left).overflowY !== "visible") {
        const lb = left.getBoundingClientRect();
        if (b.top < lb.top || b.bottom > lb.bottom) left.scrollBy({ top: b.top - lb.top - left.clientHeight / 3, behavior });
      } else {
        window.scrollBy({ top: b.top - window.innerHeight / 3, behavior });
      }
    }
    function selectLine(line, fromList, finding) {
      setActive(line);
      for (const e of selected) e.classList.remove("xv-sel");
      selected = [];
      const { key, hidden } = fieldAt(line, finding);
      const fs = byLine.get(line) || [];
      const msg = fs.map((f) => ` ${LEVEL[f.level] || f.level}${f.code ? " " + f.code : ""}: ${text(f)}`).join("");
      if (!key) {
        const o = hidden && origins[hidden];
        status.textContent = (o ? tr("st_hidden", "Zeile {n}: {field} wird in der Ansicht nicht angezeigt.", { n: line, field: [o.bt, btName(o.bt)].filter(Boolean).join(" ") })
          : tr("st_none", "Zeile {n}: kein angezeigtes Rechnungsfeld.", { n: line })) + msg;
        hideTip();
        return;
      }
      selected = fieldEls(key);
      for (const e of selected) e.classList.add("xv-sel");
      for (const r of marked) r.classList.remove("xv-hl");
      marked = markLines(origins[key].line, origins[key].end_line, "xv-hl");
      const target = selected.find(visible);
      const d = describe(key, target);
      status.textContent = tr("st_marked", "Zeile {n}: {field} – in der Rechnung markiert.", { n: line, field: d.title }) + msg;
      if (target) {
        const b = target.getBoundingClientRect();
        if (b.top < 0 || b.bottom > window.innerHeight) reveal(target, fromList);
        showTip(target, d);
      }
    }

    function selectField(key, e) {
      const o = origins[key];
      setActive(o.line);
      selected = fieldEls(key);
      for (const f of selected) f.classList.add("xv-sel");
      for (const r of marked) r.classList.remove("xv-hl");
      marked = markLines(o.line, o.end_line, "xv-hl");
      const fs = byLine.get(o.line) || [];
      const msg = fs.map((f) => ` ${LEVEL[f.level] || f.level}${f.code ? " " + f.code : ""}: ${text(f)}`).join("");
      const d = describe(key, e);
      status.textContent = tr("st_selected", "Zeile {n}: {field} – ausgewählt.", { n: o.line, field: d.title }) + msg;
      showTip(e, d);
    }
    // A click into the invoice ends a selection made in the XML (line and
    // field); with Shift held it stays, to compare it with other fields.
    function clearSelection() {
      for (const e of selected) e.classList.remove("xv-sel");
      selected = [];
      const r = rowAt(active);
      if (r) { r.classList.remove("xv-active"); r.setAttribute("aria-selected", "false"); }
      active = 0;
      code.removeAttribute("aria-activedescendant");
      status.textContent = HINT;
      if (!on) clearField();
    }

    // ---- events ----
    const onOver = (e) => {
      const t = e.target.closest("[data-f]");
      if (t && origins[t.dataset.f]) showField(t.dataset.f, t);
    };
    const onOut = (e) => {
      if (!e.relatedTarget || !doc.contains(e.relatedTarget)) clearField();
    };
    const onFocus = (e) => {
      if (stops.includes(e.target)) rove(e.target);
      const t = e.target.closest("[data-f]");
      if (t && origins[t.dataset.f]) showField(t.dataset.f, t);
    };
    const onBlur = () => clearField();
    // Click: with nothing selected, it selects the field (and its XML line);
    // with something selected, it ends that selection (Shift keeps it).
    const onClickDoc = (e) => {
      if (active || selected.length) {
        if (!e.shiftKey) clearSelection();
        return;
      }
      const t = e.target.closest("[data-f]");
      if (t && origins[t.dataset.f]) selectField(t.dataset.f, t);
    };
    const onKeyDoc = (e) => {
      if (e.key === "Escape") { clearField(); return; }
      const i = stops.indexOf(e.target);
      if (i < 0) return;
      const step = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }[e.key];
      const j = step ? i + step : e.key === "Home" ? 0 : e.key === "End" ? stops.length - 1 : -1;
      if (j < 0 || j >= stops.length) return;
      e.preventDefault();
      rove(stops[j]);
      stops[j].focus();
    };
    doc.addEventListener("mouseover", onOver);
    doc.addEventListener("mouseout", onOut);
    doc.addEventListener("focusin", onFocus);
    doc.addEventListener("focusout", onBlur);
    doc.addEventListener("keydown", onKeyDoc);
    doc.addEventListener("click", onClickDoc);

    code.addEventListener("click", (e) => {
      const r = e.target.closest(".xv-row");
      if (r) selectLine(+r.dataset.line);
    });
    code.addEventListener("focus", () => { if (!active) setActive(1); });
    code.addEventListener("keydown", (e) => {
      const maxLine = xmlLines.length;
      const step = { ArrowDown: 1, ArrowUp: -1, PageDown: 20, PageUp: -20 }[e.key];
      if (step) {
        e.preventDefault();
        let l = active || 1;
        // skip over the lines of a collapsed row
        const r = rowAt(l);
        if (step > 0 && r && r.dataset.to) l = +r.dataset.to;
        setActive(Math.max(1, Math.min(maxLine, l + step)));
      } else if (e.key === "Home" || e.key === "End") {
        e.preventDefault();
        setActive(e.key === "Home" ? 1 : maxLine);
      } else if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        const r = rowAt(active);
        // a collapsed Base64 part expands first, then the line is chosen
        const m = r && r.querySelector(".xv-more");
        if (m) m.click();
        else selectLine(active || 1);
      } else if (e.key === "Escape") {
        hideTip();
      }
    });
    let frame = 0;
    const onScroll = () => {
      if (!frame) frame = requestAnimationFrame(() => { frame = 0; placeTip(); });
    };
    // also scrolling of the columns (capture: scroll does not bubble)
    window.addEventListener("scroll", onScroll, { passive: true, capture: true });

    cur = {
      wrap, doc, pane, code,
      cleanup() {
        doc.removeEventListener("mouseover", onOver);
        doc.removeEventListener("mouseout", onOut);
        doc.removeEventListener("focusin", onFocus);
        doc.removeEventListener("focusout", onBlur);
        doc.removeEventListener("keydown", onKeyDoc);
        doc.removeEventListener("click", onClickDoc);
        wrap.removeEventListener("keydown", onFindKey);
        clearTimeout(findTimer);
        window.removeEventListener("scroll", onScroll, { capture: true });
        resized.disconnect();
        if (seen) seen.disconnect();
        unmarkFields();
      },
    };
  }

  // ---------- tooltip ----------
  let tip = null, tipTarget = null;
  function ensureTip() {
    if (tip) return;
    tip = el("div", "xv-tip");
    tip.id = "xv-tip";
    tip.hidden = true;
    tip.setAttribute("role", "tooltip");
    document.body.append(tip);
  }
  function showTip(target, d) {
    if (!target) return;
    ensureTip();
    // replaceChildren does not flatten arrays (an array would show as
    // "[object HTMLParagraphElement]"), so the findings go into one list
    const list = d.findings.length
      ? el("ul", "xv-tip-list", d.findings.map((f) => el("li", f.level === "error" ? "xv-tip-err" : "xv-tip-warn",
        `${LEVEL[f.level] || f.level}${f.code ? " " + f.code : ""}: ${text(f)}`)))
      : "";
    tip.replaceChildren(...[
      el("p", "font-semibold", d.title || tr("field", "Feld")),
      el("p", "", d.lines),
      el("p", "xv-tip-path", d.path),
      list,
    ].filter(Boolean));
    tip.hidden = false;
    tipTarget = target;
    placeTip();
  }
  function placeTip() {
    if (!tip || !tipTarget) return;
    const b = tipTarget.getBoundingClientRect();
    const box = tipTarget.closest(".xv-left");
    const lb = box ? box.getBoundingClientRect() : { top: 0, bottom: window.innerHeight };
    // out of view (column or page scrolled): hidden until it is back
    tip.hidden = b.bottom < Math.max(0, lb.top) || b.top > Math.min(window.innerHeight, lb.bottom);
    if (tip.hidden) return;
    const w = Math.min(384, window.innerWidth - 16);
    tip.style.maxWidth = w + "px";
    const left = Math.max(8, Math.min(b.left, window.innerWidth - w - 8));
    tip.style.left = left + "px";
    const below = b.bottom + 6;
    tip.style.top = below + "px";
    const h = tip.offsetHeight;
    if (below + h > window.innerHeight - 8 && b.top - h - 6 > 8) tip.style.top = (b.top - h - 6) + "px";
  }
  function hideTip() { if (tip) tip.hidden = true; tipTarget = null; }

  return { attach, detach, tokenize };
})();
