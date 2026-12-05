// rechnungsprüfer.eu – "Fehler melden". Builds a report the visitor sends
// themselves (GitHub issue, e-mail, clipboard). Nothing is sent or stored by
// this page. The validator page may pass the error in the URL fragment
// (#art=laden&fehler=…&version=…): the fragment never leaves the browser.
"use strict";

const REPO_ISSUE = "https://github.com/ExtremTechniker/einvoice-validator/issues/new";
const MAIL = "hi@extremtechniker.dev";
const MAX_URL = 7500; // GitHub refuses longer issue URLs
const MAX_MAIL = 2000; // many mail handlers (Windows, Outlook) drop longer mailto: links
const SITE_VERSION = "__VERSION__";

// Cut to at most n UTF-16 units without splitting a surrogate pair (emoji).
function cut(s, n) {
  if (s.length <= n) return s;
  const c = s.charCodeAt(n - 1);
  return s.slice(0, c >= 0xd800 && c <= 0xdbff ? n - 1 : n);
}
// encodeURIComponent throws on lone surrogates (possible in pasted text);
// replace them with U+FFFD first.
const enc = (s) => encodeURIComponent(s.replace(/[\ud800-\udbff](?![\udc00-\udfff])|(?<![\ud800-\udbff])[\udc00-\udfff]/g, "�"));

const KINDS = {
  laden: "Das Prüfprogramm lädt nicht",
  ergebnis: "Ein Prüfergebnis scheint falsch",
  datei: "Eine Datei lässt sich nicht prüfen",
  bedienung: "Darstellung oder Bedienung",
  sonstiges: "Etwas anderes",
};

const $ = (id) => document.getElementById(id);
const form = $("report");
const what = $("what");
const rule = $("rule");
const diag = $("diag");
const withDiag = $("with-diag");
const preview = $("preview");

// ---------- Values handed over by the validator page ----------
const given = new URLSearchParams(location.hash.slice(1));
// Remove them from the address bar, so they are not bookmarked or shared.
if (location.hash) history.replaceState(null, "", location.pathname + location.search);
if (Object.hasOwn(KINDS, given.get("art") ?? "")) form.elements.kind.value = given.get("art");

// ---------- Technical details (from this browser only) ----------
function diagnostics() {
  const lines = [
    `Website: ${SITE_VERSION}`,
    `Prüfprogramm: ${given.get("version") || "unbekannt"}`,
    `Browser: ${navigator.userAgent}`,
    `Als App installiert: ${matchMedia("(display-mode: standalone)").matches || navigator.standalone === true ? "ja" : "nein"}`,
    `WebAssembly: ${typeof WebAssembly === "object" ? "ja" : "nein"}, DecompressionStream: ${"DecompressionStream" in self ? "ja" : "nein"}`,
    `Sprache: ${navigator.language}, Fenster: ${innerWidth}×${innerHeight}`,
  ];
  if (given.get("fehler")) lines.push(`Fehlermeldung: ${cut(given.get("fehler"), 500)}`);
  return lines.join("\n");
}
diag.value = diagnostics();

// ---------- Report text ----------
function kind() { return form.elements.kind.value; }

function title() {
  const t = KINDS[kind()];
  const r = kind() === "ergebnis" && rule.value.trim() ? `: ${rule.value.trim()}` : "";
  return cut(`${t}${r}`, 120);
}

function body() {
  const parts = [`**Worum geht es?** ${KINDS[kind()]}`];
  if (kind() === "ergebnis" && rule.value.trim()) parts.push(`**Regel / Profil:** ${rule.value.trim()}`);
  parts.push(`**Was ist passiert?**\n\n${what.value.trim() || "(keine Beschreibung)"}`);
  if (withDiag.checked && diag.value.trim()) parts.push("**Technische Angaben**\n\n```\n" + diag.value.trim() + "\n```");
  return parts.join("\n\n");
}

function update() {
  $("rule-field").hidden = kind() !== "ergebnis";
  diag.disabled = !withDiag.checked;
  const text = body();
  preview.textContent = `${title()}\n\n${text}`;

  const github = fit((b) => `${REPO_ISSUE}?title=${enc(title())}&body=${enc(b)}`, text, MAX_URL);
  const mail = fit((b) => `mailto:${MAIL}?subject=${enc("rechnungsprüfer.eu: " + title())}&body=${enc(b)}`, text, MAX_MAIL);
  $("too-long").classList.toggle("hidden", !github.cut && !mail.cut);
  $("send-github").href = github.url;
  $("send-mail").href = mail.url;
}

// Build the link; if it is longer than max, shorten the text until it fits.
function fit(build, text, max) {
  let url = build(text);
  const shortened = url.length > max;
  for (let n = text.length; url.length > max && n > 200; ) {
    n = Math.floor(n * 0.9);
    url = build(cut(text, n) + "\n\n… (gekürzt, vollständigen Text bitte einfügen)");
  }
  return { url, cut: shortened };
}

form.addEventListener("input", update);
form.addEventListener("change", update);
form.addEventListener("submit", (e) => e.preventDefault());

$("copy").addEventListener("click", async () => {
  const note = $("copy-note");
  try {
    await navigator.clipboard.writeText(preview.textContent);
    note.textContent = "Kopiert.";
  } catch {
    // no clipboard permission: select the preview for manual copying
    getSelection().selectAllChildren(preview);
    note.textContent = "Text markiert – mit Strg+C bzw. ⌘+C kopieren.";
  }
});

update();
