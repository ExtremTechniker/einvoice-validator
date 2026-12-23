#!/bin/sh
# Prints the CHANGELOG.md section of a version as release notes, followed by
# a link to the changes since the previous version. Fails if the version has
# no section or the section is empty, so no release goes out without one.
# A pre-release (1.2.0-rc.1) without its own section gets "Unveröffentlicht".
#
#   tools/release-notes.sh 1.0.1 [CHANGELOG.md]
set -eu

version="${1#v}"
file="${2:-CHANGELOG.md}"
[ -n "$version" ] || { echo "usage: $0 VERSION [CHANGELOG.md]" >&2; exit 2; }

section="$version"
case "$version" in
*-*) grep -qF "## [$version]" "$file" || section="Unveröffentlicht" ;;
esac

notes=$(awk -v v="$section" '
	/^## \[/ {
		if (found) exit
		if (index($0, "## [" v "]") == 1) { found = 1; next }
	}
	found && /^\[.+\]: / { exit }
	found { print }
	END { if (!found) exit 1 }
' "$file") || { echo "error: $file has no section \"## [$section]\"" >&2; exit 1; }

# drop leading and trailing blank lines
notes=$(printf '%s\n' "$notes" | sed -e '/./,$!d' | sed -e ':a' -e '/^\n*$/{$d;N;ba' -e '}')
if [ -z "$notes" ]; then
	echo "error: section \"## [$section]\" in $file is empty" >&2
	exit 1
fi

printf '%s\n' "$notes"
link=$(grep -E "^\[$version\]: " "$file" | head -n1 | sed -E 's/^\[[^]]*\]: //' || true)
if [ -n "$link" ]; then
	printf '\n**Alle Änderungen**: %s\n' "$link"
fi
