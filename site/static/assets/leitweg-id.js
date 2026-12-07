// Leitweg-ID checker (/leitweg-id.html): checks format and check digits of a
// Leitweg-ID and computes missing check digits, following the KoSIT format
// specification 2.0.2 (ISO/IEC 7064 MOD 97-10, letters A=10 … Z=35, the
// hyphens are not part of the calculation). Runs only in the browser.
"use strict";

(() => {
  const form = document.getElementById("lw-form");
  if (!form) return;
  const input = document.getElementById("lw-input");
  const out = document.getElementById("lw-result");

  const LAENDER = {
    "01": "Schleswig-Holstein", "02": "Hamburg", "03": "Niedersachsen", "04": "Bremen",
    "05": "Nordrhein-Westfalen", "06": "Hessen", "07": "Rheinland-Pfalz", "08": "Baden-Württemberg",
    "09": "Bayern", "10": "Saarland", "11": "Berlin", "12": "Brandenburg",
    "13": "Mecklenburg-Vorpommern", "14": "Sachsen", "15": "Sachsen-Anhalt", "16": "Thüringen",
    "99": "Bund",
  };
  // Grobadressierung: 2 (Land/Bund), 3 (+ Regierungsbezirk), 5 (+ Landkreis),
  // 8, 9 or 12 digits (+ Gemeinde 3, Gemeindeverband 4 or both 7).
  const GROB_LEN = new Set([2, 3, 5, 8, 9, 12]);

  // ISO/IEC 7064 MOD 97-10 on the digit string, in chunks (no BigInt needed).
  function mod97(digits) {
    let r = 0;
    for (let i = 0; i < digits.length; i += 7) r = Number(String(r) + digits.slice(i, i + 7)) % 97;
    return r;
  }
  const toDigits = (s) => [...s].map((c) => (c >= "0" && c <= "9" ? c : String(c.charCodeAt(0) - 55))).join("");
  const checkDigits = (grob, fein) => String(98 - mod97(toDigits(grob + fein) + "00")).padStart(2, "0");

  function el(tag, cls, text) {
    const e = document.createElement(tag);
    if (cls) e.className = cls;
    if (text != null) e.textContent = text;
    return e;
  }

  function grobParts(grob) {
    const land = grob.slice(0, 2);
    const parts = [["Bundesland/Bund", land, LAENDER[land] || "unbekannte Kennzahl"]];
    if (grob.length >= 3) parts.push([land === "99" ? "Ordnungskennzahl des Bundes" : "Regierungsbezirk", grob[2]]);
    if (grob.length >= 5) parts.push(["Landkreis", grob.slice(3, 5)]);
    if (grob.length === 8) parts.push(["Gemeindekennzahl", grob.slice(5)]);
    if (grob.length === 9) parts.push(["Gemeindeverband", grob.slice(5)]);
    if (grob.length === 12) parts.push(["Gemeindeverband und Gemeindekennzahl", grob.slice(5)]);
    return parts;
  }

  // Recommendation of the specification (2.3): the Feinadressierung should
  // start with a letter, because the check digits ignore the hyphens and so
  // cannot detect a hyphen moved between Grob- and Feinadressierung.
  function feinHint(grob, fein) {
    if (!/^\d/.test(fein)) return null;
    const moved = fein.length > 1 ? ` – etwa ${grob}${fein[0]}-${fein.slice(1)} statt ${grob}-${fein}` : "";
    return `Hinweis: Die Feinadressierung beginnt mit einer Ziffer. Das ist zulässig; die KoSIT empfiehlt aber, sie mit einem Buchstaben beginnen zu lassen. Die Bindestriche zählen bei der Prüfziffer nicht mit, daher fällt ein verschobener Bindestrich nicht auf${moved}.`;
  }

  // Returns {ok: true|false|null, title, problems[], parts[], suggestion?, normalized?, hint?}
  function analyse(raw) {
    const t = raw.replace(/\s+/g, "").replace(/[‐‑‒–—−]/g, "-");
    if (!t) return null;
    const bad = { ok: false, title: "Keine gültige Leitweg-ID" };
    // check before upper-casing: "ß".toUpperCase() is "SS", "ı" becomes "I"
    if (/[^0-9A-Za-z-]/.test(t)) return { ...bad, problems: ["Erlaubt sind nur Ziffern, die Buchstaben A–Z und Bindestriche."] };
    const s = t.toUpperCase(); // the specification: letters are not case-sensitive
    const seg = s.split("-");

    // "grob-fein-pz", "grob-pz", or without check digits "grob" / "grob-fein"
    let grob, fein = "", pz = null;
    if (seg.length === 3) [grob, fein, pz] = seg;
    else if (seg.length === 2 && /^\d{2}$/.test(seg[1]) && GROB_LEN.has(seg[0].length)) [grob, pz] = seg;
    else if (seg.length <= 2) [grob, fein = ""] = seg;
    else return { ...bad, problems: ["Zu viele Bindestriche: Eine Leitweg-ID hat höchstens zwei."] };

    const problems = [];
    if (grob === "") problems.push("Die Grobadressierung fehlt: Vor dem ersten Bindestrich stehen 2 bis 12 Ziffern.");
    else if (!/^\d+$/.test(grob)) problems.push("Die Grobadressierung (vor dem ersten Bindestrich) besteht nur aus Ziffern.");
    else if (!GROB_LEN.has(grob.length)) problems.push(`Die Grobadressierung hat ${grob.length} Stellen; zulässig sind 2, 3, 5, 8, 9 oder 12.`);
    else if (!LAENDER[grob.slice(0, 2)]) problems.push(`Die ersten zwei Ziffern (${grob.slice(0, 2)}) sind keine Kennzahl eines Bundeslandes (01–16) oder des Bundes (99).`);
    if (seg.length === 3 && fein === "") problems.push("Zwischen den Bindestrichen fehlt die Feinadressierung.");
    if (seg.length === 2 && seg[1] === "") problems.push("Nach dem Bindestrich fehlt die Feinadressierung oder die Prüfziffer.");
    if (fein.length > 30) problems.push(`Die Feinadressierung hat ${fein.length} Zeichen; erlaubt sind höchstens 30.`);
    if (pz !== null && !/^\d{2}$/.test(pz)) problems.push("Die Prüfziffer am Ende besteht aus genau zwei Ziffern.");

    const parts = /^\d+$/.test(grob) ? grobParts(grob) : [];
    if (fein) parts.push(["Feinadressierung", fein]);
    if (problems.length) return { ...bad, problems };

    const expected = checkDigits(grob, fein);
    const base = grob + (fein ? "-" + fein : "");
    const full = base + "-" + expected;
    const hint = feinHint(grob, fein);
    if (pz === null) {
      parts.push(["Prüfziffer (berechnet)", expected]);
      return { ok: null, title: "Prüfziffer berechnet", problems: [], parts, suggestion: full, hint };
    }
    parts.push(["Prüfziffer", pz]);
    if (pz !== expected) {
      const problems = [`Zu „${base}“ gehört die Prüfziffer ${expected}, nicht ${pz}. Meist ist eine Stelle vertippt oder vertauscht – im Zweifel beim Auftraggeber nachfragen.`];
      // "991-12" can also be Grob- and Feinadressierung without check digits
      if (seg.length === 2) problems.push(`Ist „${pz}“ keine Prüfziffer, sondern die Feinadressierung, lautet die vollständige Leitweg-ID ${grob}-${pz}-${checkDigits(grob, pz)}.`);
      return { ok: false, title: "Prüfziffer passt nicht", parts, suggestion: full, problems, hint };
    }
    return { ok: true, title: "Aufbau und Prüfziffer stimmen", problems: [], parts, normalized: full, hint };
  }

  function render(res) {
    out.replaceChildren();
    if (!res) { out.hidden = true; return; }
    out.hidden = false;
    out.dataset.tone = res.ok === true ? "ok" : res.ok === false ? "bad" : "info";
    out.append(el("p", "lw-title", res.title));
    if (res.normalized) out.append(el("p", "lw-id", res.normalized));
    for (const p of res.problems) out.append(el("p", "lw-note", p));
    if (res.suggestion) {
      const p = el("p", "lw-note", res.ok === null ? "Vollständige Leitweg-ID: " : "Richtig wäre: ");
      p.append(el("code", "lw-code", res.suggestion));
      out.append(p);
    }
    if (res.parts && res.parts.length) {
      const dl = el("dl", "lw-parts");
      for (const [k, v, extra] of res.parts) {
        const row = el("div");
        row.append(el("dt", null, k));
        const dd = el("dd", null);
        dd.append(el("code", "lw-code", v));
        if (extra) dd.append(" " + extra);
        row.append(dd);
        dl.append(row);
      }
      out.append(dl);
    }
    if (res.hint) out.append(el("p", "lw-hint", res.hint));
  }

  form.addEventListener("submit", (e) => { e.preventDefault(); render(analyse(input.value)); });
  for (const b of document.querySelectorAll("[data-lw-example]")) {
    b.addEventListener("click", () => { input.value = b.dataset.lwExample; render(analyse(input.value)); input.focus(); });
  }
  // ?id=… prefills the field (the value stays in the browser)
  const pre = new URLSearchParams(location.search).get("id");
  if (pre) { input.value = pre; render(analyse(pre)); }
})();
