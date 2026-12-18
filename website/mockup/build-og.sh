#!/bin/sh
# Renders the share images (OpenGraph, Twitter) from mockup/og.svg, the
# logo and the light desktop shot (run build-desktop.sh home first):
# og-sr.jpg and og-en.jpg, 1200x630, in the site's root.
# Needs rsvg-convert (librsvg) and ImageMagick.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
site="$here/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# librsvg loads images next to the SVG, so both are linked by name.
cp "$site/logo.svg" "$tmp/logo.svg"
cp "$site/screens/home-desktop-light.jpg" "$tmp/shot.jpg"

render() {
	lang=$1 title=$2 line1=$3 line2=$4
	sed -e 's|LOGO|logo.svg|g' -e 's|SHOT|shot.jpg|g' -e "s|TITLE|$title|" \
		-e "s|LINE1|$line1|" -e "s|LINE2|$line2|" "$here/og.svg" > "$tmp/og.svg"
	rsvg-convert -w 1200 -h 630 "$tmp/og.svg" -o "$tmp/og.png"
	magick "$tmp/og.png" -background '#eaf0e8' -alpha remove -alpha off -strip \
		-quality 85 -interlace JPEG -sampling-factor 4:2:0 "$site/og-$lang.jpg"
}

render sr 'Sitniš' 'Troškovi domaćinstva' 'sa fiskalnih računa.'
render en 'Sitniš' 'Household expenses from' 'Serbian fiscal receipts.'
ls -l "$site"/og-*.jpg
