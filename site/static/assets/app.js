// rechnungsprüfer.eu – page logic. The invoice is read with the File API and
// handed to a Web Worker that runs the validator as WebAssembly; nothing is
// sent over the network. No cookies, no tracking; localStorage only holds
// choices the visitor made (theme, expert view of the app).
"use strict";

const MAX_BYTES = 20 << 20;
const $ = (id) => document.getElementById(id);
// Texts in the page's language: assets/i18n/<lang>.js, generated from
// site/i18n/<lang>.json (keys js.*) by tools/gensite.
const t = (key, vars) => self.I18N.t(key, vars);

// ---------- Integration tabs ----------
for (const tabs of document.querySelectorAll("[data-tabs]")) {
  const buttons = [...tabs.querySelectorAll('[role="tab"]')];
  const select = (btn, focus) => {
    for (const b of buttons) {
      const on = b === btn;
      b.setAttribute("aria-selected", String(on));
      b.tabIndex = on ? 0 : -1;
      $(b.getAttribute("aria-controls")).hidden = !on;
    }
    if (focus) btn.focus();
  };
  buttons.forEach((b, i) => {
    b.addEventListener("click", () => select(b));
    b.addEventListener("keydown", (e) => {
      const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
      if (d) { e.preventDefault(); select(buttons[(i + d + buttons.length) % buttons.length], true); }
    });
  });
}

// ---------- Validator ----------
const drop = $("drop");
if (drop) {
  const statusDot = $("status-dot");
  const statusText = $("status-text");
  const progress = $("progress");
  const progressBar = $("progress-bar");
  const fileInput = $("file");
  const variant = $("variant");
  const errorsOnly = $("errorsOnly");

  let worker = null;
  let isReady = false;
  let fatalError = ""; // set once the validator failed to load or stopped
  let seq = 0;
  const pending = new Map();
  let last = null; // { bytes, name } of the last validated file, for re-runs
  const urls = [];
  let validatorVersion = "";

  // Link to the report page; the details go in the URL fragment, which the
  // browser never sends to the server.
  function reportHref(kind, error) {
    const p = new URLSearchParams({ art: kind });
    if (error) p.set("fehler", String(error).slice(0, 500));
    if (validatorVersion) p.set("version", validatorVersion);
    return self.I18N.url("/fehler-melden.html") + "#" + p.toString();
  }
  function showStatusReport(error) {
    const a = $("status-report");
    a.href = reportHref("laden", error);
    a.hidden = false;
  }

  // The validator cannot run any more: report it once, answer all waiting
  // and all later validations with this error.
  function fail(error) {
    fatalError = error;
    isReady = false;
    progress.classList.add("hidden");
    setStatus(t("status_error", { error }), "bad");
    showStatusReport(error);
    for (const [, p] of pending) p({ error, fatal: true });
    pending.clear();
  }

  function setStatus(text, tone) {
    statusText.textContent = text;
    statusDot.className = "size-2 rounded-full " + ({
      idle: "bg-slate-300",
      busy: "bg-amber-400 animate-pulse",
      ok: "bg-emerald-500",
      bad: "bg-red-500",
    }[tone] || "bg-slate-300");
  }

  function startWorker() {
    if (worker) return;
    worker = new Worker("/assets/worker.js?v=__VERSION__");
    setStatus(t("status_loading"), "busy");
    progress.classList.remove("hidden");
    worker.onmessage = (e) => {
      const m = e.data;
      switch (m.type) {
        case "progress": {
          const total = m.total || 5.2e6;
          progressBar.style.width = Math.min(100, (m.loaded / total) * 100).toFixed(1) + "%";
          setStatus(t("status_loading_mb", { mb: (m.loaded / 1e6).toFixed(1) }), "busy");
          break;
        }
        case "phase":
          progressBar.style.width = "100%";
          setStatus(t("status_preparing"), "busy");
          break;
        case "ready":
          isReady = true;
          validatorVersion = m.version || "";
          $("status-report").hidden = true;
          progress.classList.add("hidden");
          setStatus(t("status_ready"), "ok");
          break;
        case "fatal":
          fail(m.key ? t(m.key, m.vars) : m.error);
          break;
        case "result": {
          const p = pending.get(m.id);
          pending.delete(m.id);
          // after a fatal error, any error result is that error, not the file's
          if (p) p(fatalError && m.result.error ? { ...m.result, fatal: true } : m.result);
          break;
        }
      }
    };
    worker.onerror = (e) => {
      fail(t("load_error", { error: e.message || t("worker_error") }));
    };
    worker.postMessage({ type: "load" });
  }

  // The validator (~5 MB) is loaded only when the first file is chosen,
  // dropped or a sample is opened: visitors who only read the page download
  // nothing. The installed app loads it at start (from its offline cache).

  function options() {
    const o = { report: variant.value };
    if (errorsOnly.checked) o.min_level = "error";
    if ($("result-tabs")) o.invoice = "1"; // the app shows the invoice too
    if (expert && expert.checked) o.expert = "true";
    return o;
  }

  function validate(bytes, name) {
    startWorker();
    last = { bytes, name };
    const id = ++seq;
    if (fatalError) return Promise.resolve(show({ error: fatalError, fatal: true }, name));
    if (!isReady) setStatus(t("status_waiting"), "busy");
    else setStatus(t("status_checking", { name }), "busy");
    // Send a copy so the original stays available for re-runs with other options.
    const copy = bytes.slice(0);
    return new Promise((resolve) => {
      pending.set(id, resolve);
      worker.postMessage({ type: "validate", id, bytes: copy, name, options: options() }, [copy]);
    }).then((r) => {
      // Validations can finish out of order (a large PDF, then a small XML):
      // only the most recent one may replace what is on screen.
      if (id === seq) show(r, name);
    });
  }

  function download(el, content, type, filename) {
    const url = URL.createObjectURL(new Blob([content], { type }));
    urls.push(url);
    el.href = url;
    el.download = filename;
  }

  function show(r, name) {
    while (urls.length) URL.revokeObjectURL(urls.pop());
    $("result-empty").classList.add("hidden");
    const body = $("result-body");
    body.classList.remove("hidden");
    body.classList.add("flex");

    const verdict = $("verdict");
    const title = $("verdict-title");
    const sub = $("verdict-sub");
    const frame = $("report");
    const tones = {
      ok: "border-emerald-200 bg-emerald-50 text-emerald-900 dark:border-emerald-900 dark:bg-emerald-950/50 dark:text-emerald-100",
      warn: "border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-900 dark:bg-amber-950/50 dark:text-amber-100",
      bad: "border-red-200 bg-red-50 text-red-900 dark:border-red-900 dark:bg-red-950/50 dark:text-red-100",
    };
    const setTone = (t) => { verdict.className = "flex flex-wrap items-center justify-between gap-3 rounded-t-2xl border-b px-5 py-4 print:hidden " + tones[t]; };
    const report = (text, kind, error) => {
      $("verdict-report").hidden = !text;
      if (!text) return;
      $("verdict-report-text").textContent = text;
      $("verdict-report-link").href = reportHref(kind, error);
    };

    if (r.error) {
      setTone("bad");
      title.textContent = t("not_checkable");
      sub.textContent = `${name}: ${translateError(r.error)}`;
      // Known problems of the file itself (not a PDF/XML, no embedded
      // invoice, empty, too large) are no fault of the validator.
      const known = r.known || translateError(r.error) !== r.error;
      // the validator itself did not load: report that, not the file
      if (r.fatal) report(t("report_load"), "laden", r.error);
      else report(known ? "" : t("report_checker"), "datei", r.error);
      $("downloads").classList.add("hidden");
      frame.classList.add("hidden");
      hideInvoice();
      if (r.fatal) setStatus(t("status_error", { error: r.error }), "bad");
      else setStatus(isReady ? t("status_ready") : t("status_failed"), isReady ? "ok" : "bad");
      return;
    }

    const rep = JSON.parse(r.json);
    setTone(rep.accepted ? (rep.warnings > 0 ? "warn" : "ok") : "bad");
    title.textContent = verdictTitle(rep);
    const parts = [name];
    if (rep.scenario_matched && rep.scenario) parts.push(rep.scenario);
    parts.push(t("counts", { errors: rep.errors, warnings: rep.warnings }));
    parts.push(`${rep.duration_ms} ms`);
    sub.textContent = parts.join(" · ");
    if (rep.processing_error) report(t("report_incomplete"), "datei", rep.processing_error);
    else report(t("report_result"), "ergebnis", "");

    const base = name.replace(/\.[^.]+$/, "") || t("file_invoice");
    $("downloads").classList.remove("hidden");
    download($("dl-html"), r.html, "text/html;charset=utf-8", `${base}-${t("file_report")}.html`);
    download($("dl-json"), r.json, "application/json", `${base}-${t("file_report")}.json`);
    download($("dl-xml"), r.xml, "application/xml", `${base}-kosit-report.xml`);

    frame.classList.remove("hidden");
    frame.onload = () => {
      themeFrame();
      linkCodes();
      sizeFrame();
    };
    frame.srcdoc = r.html;
    showInvoice(r, rep, base);
    setStatus(t("status_ready"), "ok");
    if (window.matchMedia("(max-width: 1023px)").matches) body.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  function sizeFrame() {
    const frame = $("report");
    try {
      const h = frame.contentDocument.documentElement.scrollHeight;
      if (h) frame.style.height = Math.max(384, h + 16) + "px";
    } catch { /* cross-origin: keep the default height */ }
  }

  // ---------- Installed app: the invoice itself next to the report ----------
  // app.html has two tabs, "Rechnung" (invoice-view.js) and "Prüfbericht";
  // the start page has none of these elements.
  const tabs = $("result-tabs");
  let view = "report"; // tab for the next result; "Öffnen mit" asks for the invoice
  function selectView(v, focus) {
    view = v;
    const inv = v === "invoice";
    for (const [id, on] of [["tab-invoice", inv], ["tab-report", !inv]]) {
      $(id).setAttribute("aria-selected", String(on));
      $(id).tabIndex = on ? 0 : -1;
    }
    $("panel-invoice").hidden = !inv;
    $("panel-report").hidden = inv;
    if (!inv) sizeFrame(); // measured as 0 while hidden
    if (focus) $(inv ? "tab-invoice" : "tab-report").focus();
  }
  // Expert view (app only): the source XML next to the invoice, from
  // assets/experten.js, loaded only when switched on.
  const expert = $("expert");
  const EXPERT_KEY = "rp-expertenansicht";
  let expertScript = null, titles = null;
  function loadScript(src) {
    return new Promise((resolve, reject) => {
      const s = document.createElement("script");
      s.src = src;
      s.onload = resolve;
      s.onerror = () => reject(new Error("Expertenansicht nicht ladbar"));
      document.head.append(s);
    });
  }
  // Each call (and switching off, hiding the invoice) counts up; after each
  // wait the view is attached only if no newer result or switch came since.
  let expertTurn = 0;
  async function showExpert(r) {
    const turn = ++expertTurn;
    if (window.Experten) window.Experten.detach();
    if (!expert || !expert.checked || !r.expert) return;
    try {
      expertScript = expertScript || loadScript("/assets/experten.js?v=__VERSION__");
      await expertScript;
      const ex = JSON.parse(r.expert);
      if (!titles && ex.findings && ex.findings.length) {
        try { titles = await (await fetch("/fehlercodes/titel.json?v=__VERSION__")).json(); } catch { titles = {}; }
      }
      if (turn !== expertTurn || !expert.checked) return;
      window.Experten.attach($("invoice-doc"), ex, { titles });
    } catch (e) {
      expertScript = null;
      setStatus(String(e.message || e), "bad");
    }
  }
  if (expert) {
    try { expert.checked = localStorage.getItem(EXPERT_KEY) === "1"; } catch { /* storage blocked */ }
    expert.addEventListener("change", () => {
      // stored only while on, like the theme (see datenschutz.html)
      try { if (expert.checked) localStorage.setItem(EXPERT_KEY, "1"); else localStorage.removeItem(EXPERT_KEY); } catch { /* storage blocked */ }
      if (!expert.checked) { expertTurn++; if (window.Experten) window.Experten.detach(); return; }
      if (last) { view = "invoice"; validate(last.bytes, last.name); }
    });
  }
  function hideInvoice() {
    expertTurn++;
    if (window.Experten) window.Experten.detach();
    if (!tabs) return;
    tabs.hidden = true;
    $("panel-invoice").hidden = true;
    $("panel-report").hidden = false; // the report may have been behind the invoice tab
  }
  function showInvoice(r, rep, base) {
    if (!tabs) return;
    if (!r.invoice || !window.InvoiceView) { hideInvoice(); return; }
    if (window.Experten) window.Experten.detach();
    window.InvoiceView.render($("invoice-doc"), JSON.parse(r.invoice), rep.source || {});
    showExpert(r);
    const xml = $("invoice-xml");
    xml.hidden = !r.invoice_xml;
    // octet-stream: a same-origin blob must not render the file's content as a page
    if (r.invoice_xml) download(xml, r.invoice_xml, "application/octet-stream", (rep.source && rep.source.attachment) || `${base}.xml`);
    tabs.hidden = false;
    selectView(view);
  }
  if (tabs) {
    const order = ["invoice", "report"];
    for (const v of order) {
      const btn = $("tab-" + v);
      btn.addEventListener("click", () => selectView(v));
      btn.addEventListener("keydown", (e) => {
        const next = { ArrowRight: order[(order.indexOf(v) + 1) % 2], ArrowLeft: order[(order.indexOf(v) + 1) % 2],
          Home: order[0], End: order[order.length - 1] }[e.key];
        if (next) { e.preventDefault(); selectView(next, true); }
      });
    }
    $("invoice-print").addEventListener("click", () => window.InvoiceView.print());
  }

  // Rule codes in the report (BR-DE-15, UBL-CR-646, …) link to their page
  // under /fehlercodes/ with explanation and fix. Only the shown report is
  // changed; the downloads stay as the validator wrote them.
  const CODE_RE = /\b(?:BR|UBL|CII|PEPPOL)-[A-Z0-9]+(?:-[A-Za-z0-9]+)*\b/g;
  function linkCodes() {
    let doc;
    try { doc = $("report").contentDocument; } catch { return; }
    if (!doc || !doc.body) return;
    const walker = doc.createTreeWalker(doc.body, NodeFilter.SHOW_TEXT, {
      acceptNode: (n) => (n.parentElement && n.parentElement.closest("a, script, style, textarea")
        ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
    });
    const nodes = [];
    const has = new RegExp(CODE_RE.source); // without g: no lastIndex state
    while (walker.nextNode()) if (has.test(walker.currentNode.data)) nodes.push(walker.currentNode);
    for (const node of nodes) {
      const text = node.data;
      const frag = doc.createDocumentFragment();
      let last = 0;
      for (const m of text.matchAll(CODE_RE)) {
        if (!/\d/.test(m[0])) continue;
        frag.append(text.slice(last, m.index));
        const a = doc.createElement("a");
        a.href = `${location.origin}/fehlercodes/${m[0]}.html`;
        a.target = "_blank";
        a.rel = "noopener";
        a.title = `${m[0]}: Erklärung und Lösung`;
        a.textContent = m[0];
        frag.append(a);
        last = m.index + m[0].length;
      }
      frag.append(text.slice(last));
      node.replaceWith(frag);
    }
  }

  // Our report pages use "color-scheme: light dark"; make them follow the
  // theme chosen on this page instead of only the system setting. A report
  // that declares no dark support (the KoSIT stylesheet's HTML, designed for a
  // light background) stays light: forcing dark on it gives white text on its
  // light table headers.
  function themeFrame() {
    const frame = $("report");
    try {
      const root = frame.contentDocument && frame.contentDocument.documentElement;
      if (!root) return;
      if (!("darkSupport" in root.dataset)) {
        root.dataset.darkSupport = getComputedStyle(root).colorScheme.includes("dark") ? "1" : "0";
      }
      const dark = root.dataset.darkSupport === "1" && window.siteTheme && window.siteTheme.effective() === "dark";
      root.style.colorScheme = dark ? "dark" : "light";
      // a light-only report gets an explicit white background; browsers do
      // not all paint one for a light frame inside a dark page
      if (root.dataset.darkSupport === "0") root.style.backgroundColor = "#fff";
    } catch { /* not accessible */ }
  }
  document.addEventListener("themechange", themeFrame);

  // The verdict in the page's language; the same rules as
  // report.ClerkVerdict in Go (whose German title the validator returns).
  function verdictTitle(rep) {
    if (rep.processing_error) return t("verdict_incomplete");
    if (!rep.scenario_matched || !rep.accepted) return t("verdict_rejected");
    return rep.warnings > 0 ? t("verdict_accepted_notes") : t("verdict_accepted");
  }

  // Known errors of the validator (English, from Go) in the page's language.
  function translateError(msg) {
    if (/neither a PDF nor XML/.test(msg)) return t("error_not_pdf_xml");
    if (/does not contain an embedded invoice XML/.test(msg)) return t("error_no_xml");
    if (/empty document/.test(msg)) return t("error_empty");
    return msg;
  }

  async function handleFile(file) {
    if (!file) return;
    if (file.size > MAX_BYTES) {
      show({ error: t("error_too_large"), known: true }, file.name);
      return;
    }
    validate(await file.arrayBuffer(), file.name);
  }

  fileInput.addEventListener("change", () => { handleFile(fileInput.files[0]); fileInput.value = ""; });

  for (const ev of ["dragenter", "dragover"]) drop.addEventListener(ev, (e) => { e.preventDefault(); drop.dataset.drag = ""; });
  for (const ev of ["dragleave", "drop"]) drop.addEventListener(ev, () => { delete drop.dataset.drag; });
  drop.addEventListener("drop", (e) => { e.preventDefault(); startWorker(); handleFile(e.dataTransfer.files[0]); });
  // A file dropped next to the drop zone should not navigate away from the page.
  window.addEventListener("dragover", (e) => e.preventDefault());
  window.addEventListener("drop", (e) => e.preventDefault());

  for (const btn of document.querySelectorAll("[data-sample]")) {
    btn.addEventListener("click", async () => {
      startWorker();
      const url = btn.dataset.sample;
      let bytes;
      try {
        const res = await fetch(url);
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        bytes = await res.arrayBuffer();
      } catch (e) {
        show({ error: "Die Beispielrechnung konnte nicht geladen werden (" + e.message + ")." }, url.split("/").pop());
        return;
      }
      validate(bytes, url.split("/").pop());
    });
  }

  for (const el of [variant, errorsOnly]) el.addEventListener("change", () => { if (last) validate(last.bytes, last.name); });

  // Installed app: files opened with "Open with" (File Handling API).
  if ("launchQueue" in window) {
    window.launchQueue.setConsumer(async (params) => {
      if (!params.files || !params.files.length) return;
      $("pruefen").scrollIntoView();
      if (tabs) view = "invoice"; // opened to be read: show the invoice first
      handleFile(await params.files[0].getFile());
    });
  }
  // In the app, load the validator right away: checking is what it is for.
  if (installedApp()) startWorker();
}

// ---------- Installation as an app (PWA) ----------
function installedApp() {
  return window.matchMedia("(display-mode: standalone)").matches || window.navigator.standalone === true;
}

// The service worker (offline copy of page and validator) is only registered
// in the installed app, so ordinary visits store nothing in the browser.
function registerServiceWorker() {
  if ("serviceWorker" in navigator) navigator.serviceWorker.register("/sw.js").catch(() => {});
}
if (installedApp()) registerServiceWorker();
window.addEventListener("appinstalled", () => {
  registerServiceWorker();
  const box = $("install");
  if (box) box.hidden = true;
});

const installBox = $("install");
if (installBox && !installedApp()) {
  let deferred = null;
  window.addEventListener("beforeinstallprompt", (e) => {
    e.preventDefault();
    deferred = e;
    installBox.hidden = false;
    $("install-btn").hidden = false;
  });
  $("install-btn").addEventListener("click", async () => {
    if (!deferred) return;
    deferred.prompt();
    const { outcome } = await deferred.userChoice;
    deferred = null;
    if (outcome === "accepted") installBox.hidden = true;
  });
  // iPhone/iPad: Safari has no install prompt, only "Add to Home Screen".
  const ios = /iPad|iPhone|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
  if (ios) {
    installBox.hidden = false;
    $("install-ios").hidden = false;
  }
}
