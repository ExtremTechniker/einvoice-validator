// Colour scheme: auto (follow the system), light or dark. Loaded in <head>
// before the stylesheet so the page never flashes in the wrong theme. "auto"
// is the default and stores nothing; light/dark are stored in localStorage
// ("theme") so the choice survives page loads.
"use strict";
(function () {
  var root = document.documentElement;
  var media = window.matchMedia("(prefers-color-scheme: dark)");

  function stored() {
    try {
      var t = localStorage.getItem("theme");
      return t === "light" || t === "dark" ? t : "auto";
    } catch (e) { return "auto"; }
  }
  var choice = stored();

  function effective() {
    return choice === "auto" ? (media.matches ? "dark" : "light") : choice;
  }
  function apply() {
    if (choice === "auto") root.removeAttribute("data-theme");
    else root.setAttribute("data-theme", choice);
    var buttons = document.querySelectorAll("[data-theme-choice]");
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].setAttribute("aria-checked", String(buttons[i].getAttribute("data-theme-choice") === choice));
    }
    document.dispatchEvent(new CustomEvent("themechange", { detail: effective() }));
  }
  function choose(next) {
    choice = next;
    try {
      if (next === "auto") localStorage.removeItem("theme");
      else localStorage.setItem("theme", next);
    } catch (e) { /* storage blocked: the choice lasts for this page only */ }
    apply();
  }

  apply();
  window.siteTheme = { effective: effective };
  media.addEventListener("change", function () { if (choice === "auto") apply(); });

  document.addEventListener("DOMContentLoaded", function () {
    var buttons = document.querySelectorAll("[data-theme-choice]");
    for (var i = 0; i < buttons.length; i++) {
      buttons[i].addEventListener("click", function () { choose(this.getAttribute("data-theme-choice")); });
    }
    apply();
  });

  // Language menu (<details class="lang-switch">): close it on a click
  // elsewhere or on Escape. If the focus was inside a menu that closes, it
  // moves to the menu's button (summary) instead of getting lost.
  function closeLangMenus(except) {
    var menus = document.querySelectorAll("details.lang-switch[open]");
    for (var i = 0; i < menus.length; i++) {
      if (menus[i] === except) continue;
      var hadFocus = menus[i].contains(document.activeElement);
      menus[i].removeAttribute("open");
      if (hadFocus) menus[i].querySelector("summary").focus();
    }
  }
  document.addEventListener("click", function (e) {
    closeLangMenus(e.target.closest && e.target.closest("details.lang-switch"));
  });
  document.addEventListener("keydown", function (e) {
    if (e.key === "Escape") closeLangMenus(null);
  });
})();
