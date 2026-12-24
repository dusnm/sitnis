#!/bin/sh
# Renders one of the app's screens in a phone (mockup/phone.svg) for light
# and dark to screens/NAME-phone-{light,dark}.{webp,jpg}.
#
#   website/mockup/build.sh NAME light.png dark.png
#
# NAME is the screen (home, budget, scan, stats, obligations, expense). The
# screenshots are 412x848 CSS pixels (the phone's screen, 206x424 in the
# SVG), e.g. 3.5x: 1442x2968. The phone is rendered at 3x its displayed
# 320 px. The WebP keeps its transparency, so it sits on any of the site's
# themes; the JPEG (for browsers without WebP) is flattened onto the
# Sitniš theme's background. Needs rsvg-convert (librsvg) and ImageMagick.
set -eu
[ $# -eq 3 ] || { echo "usage: $0 NAME light.png dark.png" >&2; exit 2; }
name=$1
shift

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
	magick "$tmp/phone.png" -strip -quality 82 -define webp:method=6 -define webp:alpha-quality=90 "$out/$name-phone-$mode.webp"
	magick "$tmp/phone.png" -background "$bg" -alpha remove -alpha off -strip -quality 82 -interlace JPEG -sampling-factor 4:2:0 "$out/$name-phone-$mode.jpg"
}

mkdir -p "$out"
render light "$1" '#eaf0e8'
render dark "$2" '#0e1712'
ls -l "$out"/"$name"-phone-*
