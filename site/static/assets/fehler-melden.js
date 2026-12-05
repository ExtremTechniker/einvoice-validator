// rechnungsprüfer.eu – "Fehler melden". Builds a report the visitor sends
// themselves (GitHub issue, e-mail, clipboard). Nothing is sent or stored by
// this page. The validator page may pass the error in the URL fragment
// (#art=laden&fehler=…&version=…): the fragment never leaves the browser.
"use strict";

const REPO_ISSUE = "https://github.com/ExtremTechniker/einvoice-validator/issues/new";
const MAIL = "hi@extremtechniker.dev";
const MAX_URL = 7500; // GitHub refuses longer issue URLs
const SITE_VERSION = "__VERSION__";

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
if (given.get("art") in KINDS) form.elements.kind.value = given.get("art");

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
  if (given.get("fehler")) lines.push(`Fehlermeldung: ${given.get("fehler").slice(0, 500)}`);
  return lines.join("\n");
}
diag.value = diagnostics();

// ---------- Report text ----------
function kind() { return form.elements.kind.value; }

function title() {
  const t = KINDS[kind()];
  const r = kind() === "ergebnis" && rule.value.trim() ? `: ${rule.value.trim()}` : "";
  return `${t}${r}`.slice(0, 120);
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

  const issueURL = (b) => `${REPO_ISSUE}?title=${encodeURIComponent(title())}&body=${encodeURIComponent(b)}`;
  let url = issueURL(text);
  const tooLong = url.length > MAX_URL;
  // shorten from the original text until the link fits
  for (let n = text.length; url.length > MAX_URL && n > 200; ) {
    n = Math.floor(n * 0.9);
    url = issueURL(text.slice(0, n) + "\n\n… (gekürzt, vollständiger Text folgt)");
  }
  $("too-long").classList.toggle("hidden", !tooLong);
  $("send-github").href = url;
  $("send-mail").href = `mailto:${MAIL}?subject=${encodeURIComponent("rechnungsprüfer.eu: " + title())}&body=${encodeURIComponent(text)}`;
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
