// Runs the validator (Go → WebAssembly) off the main thread. Invoice files
// arrive by postMessage and never leave this browser.
importScripts("wasm_exec.js?v=__VERSION__");

const WASM_URL = "validator.wasm.gz?v=__WASM_VERSION__";

let ready = null;

function post(type, data) {
  self.postMessage({ type, ...data });
}

async function download() {
  const res = await fetch(WASM_URL);
  if (!res.ok) throw Object.assign(new Error(`HTTP ${res.status}`), { key: "worker_http", vars: { status: res.status } });
  const total = Number(res.headers.get("Content-Length")) || 0;
  const reader = res.body.getReader();
  const chunks = [];
  let loaded = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    chunks.push(value);
    loaded += value.length;
    post("progress", { loaded, total });
  }
  let bytes = new Uint8Array(loaded);
  let off = 0;
  for (const c of chunks) { bytes.set(c, off); off += c.length; }
  // The file is stored gzip-compressed. Some servers already undo the
  // compression in transit (Content-Encoding), so look at the magic bytes.
  if (bytes[0] === 0x1f && bytes[1] === 0x8b) {
    const stream = new Blob([bytes]).stream().pipeThrough(new DecompressionStream("gzip"));
    bytes = new Uint8Array(await new Response(stream).arrayBuffer());
  }
  return bytes;
}

async function load() {
  const bytes = await download();
  post("phase", { phase: "init" });
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(bytes, go.importObject);
  const started = new Promise((resolve, reject) => {
    self.addEventListener("einvoice-ready", resolve, { once: true });
    self.addEventListener("einvoice-error", (e) => reject(new Error(e.detail)), { once: true });
  });
  go.run(instance).then(() => post("fatal", { error: "validator exited", key: "worker_exited" }));
  await started;
  post("ready", { version: self.einvoiceVersion });
}

self.onmessage = async (e) => {
  const msg = e.data;
  if (!ready) {
    ready = load();
    // key/vars: a text of assets/i18n/<lang>.js, translated by the page
    ready.catch((err) => post("fatal", { error: String(err && err.message || err), key: err && err.key, vars: err && err.vars }));
  }
  if (msg.type === "load") return;
  if (msg.type === "validate") {
    try {
      await ready;
      const result = await self.einvoiceValidate(new Uint8Array(msg.bytes), msg.name, msg.options);
      post("result", { id: msg.id, result });
    } catch (err) {
      post("result", { id: msg.id, result: { error: String(err && err.message || err) } });
    }
  }
};
