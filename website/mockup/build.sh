#!/bin/sh
# Renders the hero's phone (mockup/phone.svg with the app's screen) for
# light and dark to screens/phone-{light,dark}.{webp,jpg}.
#
#   website/mockup/build.sh light.png dark.png
#
# The screenshots are the app's home page at 412x848 CSS pixels (the
# phone's screen, 206x424 in the SVG), e.g. 3.5x: 1442x2968. The phone is
# rendered at 3x its displayed 320 px and flattened onto the page's
# background (--bg in style.css), so the JPEG needs no transparency.
# Needs rsvg-convert (librsvg) and ImageMagick.
set -eu
[ $# -eq 2 ] || { echo "usage: $0 light.png dark.png" >&2; exit 2; }

here=$(cd "$(dirname "$0")" && pwd)
out="$here/../screens"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

render() {
	mode=$1 shot=$2 bg=$3
	# The screen is 206 of the phone's 240 units: 824 px at 960 wide.
	# librsvg loads images next to the SVG, so the screen is linked by name.
	magick "$shot" -resize 824x1696! -strip "$tmp/screen.png"
	sed 's|SCREEN|screen.png|g' "$here/phone.svg" > "$tmp/phone.svg"
	rsvg-convert -w 960 -h 1800 "$tmp/phone.svg" -o "$tmp/phone.png"
	magick "$tmp/phone.png" -background "$bg" -alpha remove -alpha off "$tmp/flat.png"
	magick "$tmp/flat.png" -strip -quality 82 -define webp:method=6 "$out/phone-$mode.webp"
	magick "$tmp/flat.png" -strip -quality 82 -interlace JPEG -sampling-factor 4:2:0 "$out/phone-$mode.jpg"
}

mkdir -p "$out"
render light "$1" '#f6f7f5'
render dark "$2" '#111412'
ls -l "$out"/phone-*
