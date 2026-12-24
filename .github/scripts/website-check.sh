#!/bin/sh
# Checks that every release the website links to is published, so the
# site never goes live pointing at a release that isn't out yet:
#   - each download link (…/releases/download/TAG/FILE) is a file of that
#     GitHub release, e.g. the desktop app's packages;
#   - each release named in the install guides (…/archive/refs/tags/vX.Y.Z,
#     git clone --branch vX.Y.Z) has a published GitHub release.
#
#   .github/scripts/website-check.sh [website]
#
# Needs gh (GH_TOKEN in CI). Exits 1, listing what's missing.
set -eu

dir=${1:-website}
repo=dusnm/sitnis
missing=0

# grep_pages PATTERN: each match in the site's pages, once.
grep_pages() { find "$dir" -name '*.html' -not -path '*/mockup/*' -exec grep -ohE "$1" {} + | sort -u; }

# Release tags and files linked for download.
for link in $(grep_pages "https://github.com/$repo/releases/download/[^\"' <]+"); do
	rest=${link#https://github.com/"$repo"/releases/download/}
	tag=${rest%%/*}
	file=${rest#*/}
	assets=$(gh release view "$tag" -R "$repo" --json assets -q '.assets[].name' 2>/dev/null) || {
		echo "missing release $tag (linked as $link)" >&2
		missing=1
		continue
	}
	printf '%s\n' "$assets" | grep -qxF "$file" || {
		echo "release $tag has no file $file" >&2
		missing=1
	}
done

# Server releases the install guides name.
for tag in $(grep_pages "archive/refs/tags/v[0-9]+\.[0-9]+\.[0-9]+|--branch v[0-9]+\.[0-9]+\.[0-9]+" | grep -oE 'v[0-9.]+$' | sort -u); do
	gh release view "$tag" -R "$repo" --json isDraft -q 'if .isDraft then error("draft") else empty end' >/dev/null 2>&1 || {
		echo "the install guide names $tag, which isn't a published release" >&2
		missing=1
	}
done

[ $missing = 0 ] && echo "ok: every release the website links to is published"
exit $missing
