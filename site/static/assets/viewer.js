// rechnungsprüfer.eu – XRechnung viewer. The file is read with the File API
// and handed to the same Web Worker as on the start page; the validator
// (WebAssembly) returns the invoice content (invoice.Data as JSON) along with
// the verdict, invoice-view.js shows it. Text only, never HTML from the file.
"use strict";

(function () {
  const MAX_BYTES = 20 << 20;
  const $ = (id) => document.getElementById(id);
  const drop = $("drop");
  if (!drop) return;

  const { el, blobURL } = window.InvoiceView;

  // ---------- validation summary ----------
  const TONES = {
    ok: "border-emerald-200 bg-emerald-50 text-emerald-900 dark:border-emerald-900 dark:bg-emerald-950/50 dark:text-emerald-100",
    warn: "border-amber-200 bg-amber-50 text-amber-900 dark:border-amber-900 dark:bg-amber-950/50 dark:text-amber-100",
    bad: "border-red-200 bg-red-50 text-red-900 dark:border-red-900 dark:bg-red-950/50 dark:text-red-100",
  };
  function renderCheck(r, rep) {
    const box = $("check");
    const tone = rep.accepted ? (rep.warnings > 0 ? "warn" : "ok") : "bad";
    box.className = "mb-4 rounded-xl border px-5 py-4 text-sm print:hidden " + TONES[tone];
    box.replaceChildren(el("p", "font-semibold", r.verdict), r.advice ? el("p", "mt-1", r.advice) : "");
    const errs = (rep.messages || []).filter((m) => m.level === "error");
    if (errs.length) {
      // one entry per rule, with the German title of its error code page
      const seen = new Map();
      for (const m of errs) {
        const key = m.code || m.text;
        if (!seen.has(key)) seen.set(key, m);
      }
      const list = el("ul", "mt-2 list-disc space-y-1 pl-5");
      for (const m of [...seen.values()].slice(0, 10)) {
        const li = el("li");
        if (m.code && titles && titles[m.code]) { // only codes with a page
          const a = el("a", "font-mono font-medium underline underline-offset-2", m.code);
          a.href = `/fehlercodes/${encodeURIComponent(m.code)}.html`;
          a.target = "_blank";
          a.rel = "noopener";
          li.append(a, ": ");
        }
        li.append((titles && titles[m.code]) || m.text || "");
        list.append(li);
      }
      if (seen.size > 10) list.append(el("li", "", `… und ${seen.size - 10} weitere`));
      const n = seen.size;
      box.append(el("details", "mt-2", el("summary", "cursor-pointer font-medium", `${n} Fehler anzeigen`), list));
    }
    const more = el("p", "mt-2", "Ausführlicher Prüfbericht: ");
    const a = el("a", "font-medium underline underline-offset-2", "Rechnung prüfen");
    a.href = "/#pruefen";
    more.append(a);
    box.append(more);
  }

  function showError(text) {
    $("result").hidden = false;
    const box = $("check");
    box.className = "mb-4 rounded-xl border px-5 py-4 text-sm " + TONES.bad;
    box.replaceChildren(el("p", "font-semibold", "Diese Datei lässt sich nicht anzeigen"), el("p", "mt-1", text));
    $("doc").hidden = true;
    $("print").hidden = true;
    $("dl-xml").hidden = true;
  }

  function translateError(msg) {
    if (/neither a PDF nor XML/.test(msg)) return "Die Datei ist weder PDF noch XML.";
    if (/does not contain an embedded invoice XML/.test(msg)) return "Die PDF enthält keine eingebettete Rechnungs-XML – sie ist also keine ZUGFeRD- oder Factur-X-Rechnung, sondern eine gewöhnliche PDF.";
    if (/empty document/.test(msg)) return "Die Datei ist leer.";
    return msg;
  }

  // German titles of the error codes (generated with the error code pages),
  // loaded once and only when an invoice has errors.
  let titles = null;
  async function loadTitles() {
    if (titles) return;
    try {
      const res = await fetch("/fehlercodes/titel.json?v=__VERSION__");
      titles = res.ok ? await res.json() : {};
    } catch { titles = {}; }
  }

  async function show(r, name) {
    if (r.error) { showError(translateError(r.error)); return; }
    const rep = JSON.parse(r.json);
    if (rep.errors > 0) await loadTitles();
    if (!r.invoice) {
      showError("Die Datei ist keine E-Rechnung im Format XRechnung, ZUGFeRD 2 oder Factur-X (UBL oder CII).");
      return;
    }
    $("result").hidden = false;
    $("doc").hidden = false;
    $("print").hidden = false;
    window.InvoiceView.render($("doc"), JSON.parse(r.invoice), rep.source || {});
    renderCheck(r, rep);
    const dl = $("dl-xml");
    dl.hidden = !r.invoice_xml;
    if (r.invoice_xml) {
      // octet-stream: a same-origin blob must not render the file's content as a page
      dl.href = blobURL(r.invoice_xml, "application/octet-stream");
      dl.download = (rep.source && rep.source.attachment) || (name.replace(/\.[^.]+$/, "") + ".xml");
    }
    document.title = `${name} – XRechnung Viewer`;
    $("result").scrollIntoView({ behavior: "smooth", block: "start" });
  }

  // ---------- worker (same as the start page) ----------
  let worker = null, isReady = false, fatal = "", seq = 0;
  const pending = new Map();
  function setStatus(text, tone) {
    $("status-text").textContent = text;
    $("status-dot").className = "size-2 rounded-full " + ({ busy: "bg-amber-400 animate-pulse", ok: "bg-emerald-500", bad: "bg-red-500" }[tone] || "bg-slate-300");
  }
  function startWorker() {
    if (worker) return;
    worker = new Worker("/assets/worker.js?v=__VERSION__");
    setStatus("Anzeigeprogramm wird geladen …", "busy");
    $("progress").classList.remove("hidden");
    worker.onmessage = (e) => {
      const m = e.data;
      if (m.type === "progress") {
        $("progress-bar").style.width = Math.min(100, (m.loaded / (m.total || 5.2e6)) * 100).toFixed(1) + "%";
      } else if (m.type === "phase") {
        $("progress-bar").style.width = "100%";
        setStatus("Wird vorbereitet (einmalig einige Sekunden) …", "busy");
      } else if (m.type === "ready") {
        isReady = true;
        $("progress").classList.add("hidden");
        setStatus("Bereit: Rechnung hineinziehen.", "ok");
      } else if (m.type === "fatal") {
        fail(m.error);
      } else if (m.type === "result") {
        const p = pending.get(m.id);
        pending.delete(m.id);
        if (p) p(m.result);
      }
    };
    worker.onerror = (e) => fail(e.message || "Worker-Fehler");
    worker.postMessage({ type: "load" });
  }
  function fail(error) {
    fatal = error;
    $("progress").classList.add("hidden");
    setStatus("Das Anzeigeprogramm konnte nicht geladen werden: " + error, "bad");
    for (const [, p] of pending) p({ error });
    pending.clear();
  }

  function open(bytes, name) {
    startWorker();
    if (fatal) { showError(fatal); return; }
    const id = ++seq;
    setStatus(isReady ? `Öffne ${name} …` : "Wird geöffnet, sobald das Anzeigeprogramm geladen ist …", "busy");
    new Promise((resolve) => {
      pending.set(id, resolve);
      // short report: verdict and errors only, no XPath locations
      worker.postMessage({ type: "validate", id, bytes, name, options: { report: "short", invoice: "1" } }, [bytes]);
    }).then((r) => {
      if (id !== seq) return; // a newer file was opened meanwhile
      if (!fatal) setStatus("Bereit: Rechnung hineinziehen.", "ok");
      return show(r, name);
    }).catch((e) => showError(String(e && e.message || e)));
  }

  async function handleFile(file) {
    if (!file) return;
    if (file.size > MAX_BYTES) { showError("Die Datei ist größer als 20 MB."); return; }
    open(await file.arrayBuffer(), file.name);
  }

  const input = $("file");
  input.addEventListener("change", () => { handleFile(input.files[0]); input.value = ""; });
  for (const ev of ["dragenter", "dragover"]) drop.addEventListener(ev, (e) => { e.preventDefault(); drop.dataset.drag = ""; });
  for (const ev of ["dragleave", "drop"]) drop.addEventListener(ev, () => { delete drop.dataset.drag; });
  drop.addEventListener("drop", (e) => { e.preventDefault(); handleFile(e.dataTransfer.files[0]); });
  window.addEventListener("dragover", (e) => e.preventDefault());
  window.addEventListener("drop", (e) => e.preventDefault());
  for (const btn of document.querySelectorAll("[data-sample]")) {
    btn.addEventListener("click", async () => {
      startWorker();
      const url = btn.dataset.sample;
      try {
        const res = await fetch(url);
        if (!res.ok) throw new Error(`HTTP ${res.status}`);
        open(await res.arrayBuffer(), url.split("/").pop());
      } catch (e) {
        showError("Die Beispielrechnung konnte nicht geladen werden (" + e.message + ").");
      }
    });
  }
  $("again").addEventListener("click", () => { drop.scrollIntoView({ behavior: "smooth", block: "center" }); input.click(); });

  $("print").addEventListener("click", () => window.InvoiceView.print());
})();
