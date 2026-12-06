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
// replace them with U+FFFD first. No lookbehind: Safari < 16.4 cannot parse it.
const enc = (s) => encodeURIComponent(s.replace(/[\ud800-\udbff][\udc00-\udfff]|[\ud800-\udfff]/g, (m) => (m.length === 2 ? m : "\ufffd")));

// Texts in the page's language: assets/i18n/<lang>.js (keys js.report_*).
const t = (key, vars) => self.I18N.t("report_" + key, vars);

const KINDS = Object.fromEntries(["laden", "ergebnis", "datei", "bedienung", "sonstiges"].map((k) => [k, t("kind_" + k)]));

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
if (Object.prototype.hasOwnProperty.call(KINDS, given.get("art") ?? "")) form.elements.kind.value = given.get("art");

// ---------- Technical details (from this browser only) ----------
function diagnostics() {
  const yes = (b) => (b ? t("yes") : t("no"));
  const lines = [
    t("diag_site", { v: SITE_VERSION }),
    t("diag_validator", { v: given.get("version") || t("unknown") }),
    t("diag_browser", { v: navigator.userAgent }),
    t("diag_installed", { v: yes(matchMedia("(display-mode: standalone)").matches || navigator.standalone === true) }),
    t("diag_features", { wasm: yes(typeof WebAssembly === "object"), ds: yes("DecompressionStream" in self) }),
    t("diag_window", { lang: navigator.language, w: innerWidth, h: innerHeight }),
  ];
  if (given.get("fehler")) lines.push(t("diag_error", { v: cut(given.get("fehler"), 500) }));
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

const SHORTENED = t("shortened");
const description = () => what.value.trim() || t("no_description");
const details = () => (withDiag.checked ? diag.value.trim() : "");

// The report text. For links that would be too long, fit() passes a shorter
// description and details; the code block is always closed and the note
// about the shortening stays outside it.
function body({ desc = description(), info = details(), shortened = false, minimal = false } = {}) {
  const parts = [`**${t("h_kind")}** ${KINDS[kind()]}`];
  if (!minimal) {
    if (kind() === "ergebnis" && rule.value.trim()) parts.push(`**${t("h_rule")}** ${rule.value.trim()}`);
    parts.push(`**${t("h_what")}**\n\n${desc}`);
    if (info) parts.push(`**${t("h_diag")}**\n\n` + "```\n" + info + "\n```");
  }
  if (shortened) parts.push(SHORTENED);
  return parts.join("\n\n");
}

function update() {
  $("rule-field").hidden = kind() !== "ergebnis";
  diag.disabled = !withDiag.checked;
  const text = body();
  preview.textContent = `${title()}\n\n${text}`;

  const github = fit((b) => `${REPO_ISSUE}?title=${enc(title())}&body=${enc(b)}`, MAX_URL);
  const mail = fit((b) => `mailto:${MAIL}?subject=${enc("rechnungsprüfer.eu: " + title())}&body=${enc(b)}`, MAX_MAIL);
  $("too-long").classList.toggle("hidden", !github.cut && !mail.cut);
  $("send-github").href = github.url;
  $("send-mail").href = mail.url;
}

// Build the link; if it is longer than max, shorten first the description,
// then the technical details. If even that is too long (very long rule
// field, text that encodes to many characters), keep only the kind and the
// note: the visitor pastes the copied text instead.
function fit(build, max) {
  const full = build(body());
  if (full.length <= max) return { url: full, cut: false };
  const desc = description();
  const info = details();
  for (let n = Math.floor(desc.length * 0.9); n > 200; n = Math.floor(n * 0.9)) {
    const url = build(body({ desc: cut(desc, n) + " …", shortened: true }));
    if (url.length <= max) return { url, cut: true };
  }
  const short = desc.length > 200 ? cut(desc, 200) + " …" : desc;
  for (let n = info.length; n > 200; n = Math.floor(n * 0.9)) {
    const url = build(body({ desc: short, info: cut(info, n), shortened: true }));
    if (url.length <= max) return { url, cut: true };
  }
  return { url: build(body({ minimal: true, shortened: true })), cut: true };
}

form.addEventListener("input", update);
form.addEventListener("change", update);
form.addEventListener("submit", (e) => e.preventDefault());

$("copy").addEventListener("click", async () => {
  const note = $("copy-note");
  try {
    await navigator.clipboard.writeText(preview.textContent);
    note.textContent = t("copied");
  } catch {
    // no clipboard permission: select the preview for manual copying
    getSelection().selectAllChildren(preview);
    note.textContent = t("selected");
  }
});

update();
