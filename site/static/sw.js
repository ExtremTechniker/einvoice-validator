// Service worker of the installed app (registered only when the site runs as
// an installed app, see app.js). Keeps the app page (app.html), the
// XRechnung viewer, all scripts and the validator (WebAssembly) in Cache
// Storage so invoices can be checked and read offline. Invoices
// themselves are never cached: they are read from disk and never fetched.
"use strict";

const SHELL = "rp-shell-__VERSION__";
const WASM = "rp-wasm-__WASM_VERSION__";
const WASM_URL = "/assets/validator.wasm.gz?v=__WASM_VERSION__";
const SHELL_URLS = [
  "/app.html",
  "/",
  "/impressum.html",
  "/datenschutz.html",
  "/fehler-melden.html",
  "/xrechnung-viewer.html",
  "/manifest.webmanifest",
  "/favicon.svg",
  "/icons/icon-192.png",
  "/assets/site.css?v=__VERSION__",
  "/assets/theme.js?v=__VERSION__",
  "/assets/app.js?v=__VERSION__",
  "/assets/invoice-view.js?v=__VERSION__",
  "/assets/viewer.js?v=__VERSION__",
  "/assets/experten.js?v=__VERSION__",
  "/fehlercodes/titel.json?v=__VERSION__",
  "/assets/fehler-melden.js?v=__VERSION__",
  "/assets/worker.js?v=__VERSION__",
  "/assets/wasm_exec.js?v=__VERSION__",
  "/samples/rechnung-gueltig.xml",
  "/samples/rechnung-fehlerhaft.xml",
];

self.addEventListener("install", (event) => {
  event.waitUntil((async () => {
    const shell = await caches.open(SHELL);
    await shell.addAll(SHELL_URLS.map((u) => new Request(u, { cache: "reload" })));
    // The validator is large (~5 MB); download it again only when it changed.
    const wasm = await caches.open(WASM);
    if (!(await wasm.match(WASM_URL))) await wasm.add(WASM_URL);
    await self.skipWaiting();
  })());
});

self.addEventListener("activate", (event) => {
  event.waitUntil((async () => {
    for (const key of await caches.keys()) {
      if (key.startsWith("rp-") && key !== SHELL && key !== WASM) await caches.delete(key);
    }
    await self.clients.claim();
  })());
});

self.addEventListener("fetch", (event) => {
  const req = event.request;
  const url = new URL(req.url);
  if (req.method !== "GET" || url.origin !== self.location.origin) return;

  // Pages: network first so updates arrive, cached copy when offline.
  if (req.mode === "navigate") {
    event.respondWith((async () => {
      try {
        const res = await fetch(req);
        if (res.ok && url.search === "") (await caches.open(SHELL)).put(req, res.clone());
        return res;
      } catch {
        return (await caches.match(req, { ignoreSearch: true })) || (await caches.match("/app.html")) || Response.error();
      }
    })());
    return;
  }

  // Everything else is versioned (?v=…) or static: cache first.
  event.respondWith((async () => {
    const hit = await caches.match(req);
    if (hit) return hit;
    const res = await fetch(req);
    if (res.ok && url.searchParams.has("v")) {
      const cache = await caches.open(url.pathname.endsWith(".wasm.gz") ? WASM : SHELL);
      cache.put(req, res.clone());
    }
    return res;
  })());
});
