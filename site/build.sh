#!/usr/bin/env bash
# Builds the website into site/dist: static pages, one page per error code
# (tools/genfehlercodes), Tailwind CSS, the validator as WebAssembly
# (gzip-compressed), sample invoices and license texts.
# Needs Go and Node (npm ci in site/ once). Used locally and by
# .github/workflows/pages.yml.
set -euo pipefail
cd "$(dirname "$0")"

version=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
date=$(date -u +%Y-%m-%d)
out=dist

# Empty dist/ instead of replacing it, so a preview server serving it keeps working.
mkdir -p "$out"
find "$out" -mindepth 1 -delete
cp -R static/. "$out/"

echo "fehlercodes"
(cd .. && go run ./tools/genfehlercodes -rules rules -src site/src/fehlercodes -out "site/$out")

echo "wasm ($version)"
GOOS=js GOARCH=wasm go build -trimpath -ldflags "-s -w -X main.version=$version" \
  -o "$out/assets/validator.wasm" ../cmd/wasm
gzip -9n "$out/assets/validator.wasm"
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$out/assets/"
wasm_hash=$(sha256sum "$out/assets/validator.wasm.gz" | cut -c1-16)

echo "samples, licenses"
mkdir -p "$out/samples" "$out/lizenzen"
cp ../testdata/valid-en16931.xml "$out/samples/rechnung-gueltig.xml"
cp ../testdata/kosit/broken.xml "$out/samples/rechnung-fehlerhaft.xml"
for f in LICENSE NOTICE THIRD_PARTY_LICENSES; do cp "../$f" "$out/lizenzen/$f.txt"; done

echo "css"
npx --no-install tailwindcss -i src/site.css -o "$out/assets/site.css" --minify

echo "dates"
# lastmod/dateModified: the date of the last commit that changed the content,
# not the build date, so search engines see a change only where there is one.
# Today for files without a commit (or without git).
lastmod() {
  local d
  d=$(git log -1 --format=%cs -- "$@" 2>/dev/null || true)
  echo "${d:-$date}"
}
# __DATE:file__ (file relative to static/): sitemap-seiten.xml and
# dateModified of the pages
for p in $(grep -oh '__DATE:[^_]*__' "$out/sitemap-seiten.xml" "$out"/*.html | sort -u); do
  f=${p#__DATE:}
  sed -i "s|$p|$(lastmod "static/${f%__}")|g" "$out/sitemap-seiten.xml" "$out"/*.html
done
pages_date=$(grep -o '<lastmod>[0-9-]*' "$out/sitemap-seiten.xml" | cut -c10- | sort | tail -n1)
# error code pages: rules, explanations and the generator
rules_date=$(lastmod ../rules src/fehlercodes ../tools/genfehlercodes)

# Version placeholders: cache busting and the version shown on the page.
find "$out" -type f \( -name '*.html' -o -name '*.js' -o -name '*.xml' \) -print0 |
  xargs -0 sed -i "s/__VERSION__/$version/g; s/__WASM_VERSION__/$wasm_hash/g;
    s/__RULES_DATE__/$rules_date/g; s/__PAGES_DATE__/${pages_date:-$date}/g"

du -sh "$out" "$out/assets/validator.wasm.gz"
