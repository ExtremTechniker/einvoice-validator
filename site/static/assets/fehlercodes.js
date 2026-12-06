// Search on the error code overview (/fehlercodes/): filters the lists while
// typing; Enter on a full code opens its page, even if the code is listed on
// a group page (UBL-CR-…, CII-SR-…).
"use strict";

(() => {
  const input = document.getElementById("code-search");
  if (!input) return;
  const hint = document.getElementById("code-search-hint");
  const items = [...document.querySelectorAll("[data-filter-list] li")];
  const sections = [...document.querySelectorAll("section.group")];
  const codeRe = /^(BR|UBL|CII|PEPPOL)-[A-Z0-9]+(-[A-Za-z0-9]+)*$/i;

  const norm = (s) => s.toLowerCase().replace(/\s+/g, " ").trim();

  function filter() {
    const q = norm(input.value);
    let shown = 0;
    for (const li of items) {
      const hit = !q || norm(li.dataset.code).includes(q);
      li.hidden = !hit;
      if (hit) shown++;
    }
    for (const s of sections) {
      const list = s.querySelector("[data-filter-list]");
      // groups with their own page have no list here: hide them while searching
      s.hidden = q !== "" && (!list || !list.querySelector("li:not([hidden])"));
    }
    if (!q) {
      hint.hidden = true;
    } else if (codeRe.test(q)) {
      hint.hidden = false;
      hint.textContent = `Enter öffnet die Seite zu ${q.toUpperCase()}.`;
    } else {
      hint.hidden = false;
      hint.textContent = shown === 1 ? "1 Treffer" : `${shown} Treffer`;
    }
  }

  input.addEventListener("input", filter);
  input.addEventListener("keydown", (e) => {
    if (e.key !== "Enter") return;
    const q = input.value.trim();
    if (!codeRe.test(q)) return;
    // listed codes keep their exact spelling (BR-DE-23-a); others (UBL-CR-…,
    // CII-SR-…, listed on group pages) are all upper case
    const code = q.toUpperCase();
    const exact = items.find((li) => li.dataset.code.split(" ")[0].toLowerCase() === q.toLowerCase());
    location.href = exact ? exact.querySelector("a").href : `/fehlercodes/${code}.html`;
  });
  if (input.value) filter();
})();
