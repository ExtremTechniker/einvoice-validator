#!/bin/sh
# Writes THIRD_PARTY_LICENSES (license texts of the Go modules linked into the
# binary) and appends the module list to NOTICE. Run after dependency updates:
#   sh tools/third-party-licenses.sh
set -eu
cd "$(dirname "$0")/.."
main=$(go list -m)
mods=$(go list -deps -f '{{with .Module}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}' ./cmd/einvoice-validator | sort -u | grep -v "^$main|")
out=THIRD_PARTY_LICENSES
: > "$out"
sed -i '/^- [a-z0-9.]*\/[^ ]* v[0-9]/d' NOTICE
echo "$mods" | while IFS='|' read -r path version dir; do
  [ -n "$path" ] || continue
  lic=$(ls "$dir" | grep -iE '^(licen[cs]e|copying)(\.(md|txt))?$' | head -1 || true)
  if [ -z "$lic" ]; then echo "no license file for $path" >&2; exit 1; fi
  printf '================================================================================\n%s %s\n================================================================================\n\n' "$path" "$version" >> "$out"
  cat "$dir/$lic" >> "$out"
  printf '\n\n' >> "$out"
  echo "- $path $version" >> NOTICE
done
echo "wrote $out"
