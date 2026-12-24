#!/bin/sh
# Renders one of the app's screens in a GNOME Web window (mockup/desktop.svg)
# for light and dark to screens/NAME-desktop-{light,dark}.{webp,jpg}.
#
#   website/mockup/build-desktop.sh NAME light.png dark.png
#
# NAME is the screen (home, budget, scan, stats, obligations, expense). The
# screenshots are 1280x800 CSS pixels, e.g. 2x: 2560x1600. The window is
# rendered 2000 px wide (shown up to about 1000). The WebP keeps its
# transparency (the rounded corners and the shadow), so it sits on any of
# the site's themes; the JPEG is flattened onto the Sitniš theme's
# background. Needs rsvg-convert (librsvg) and ImageMagick.
set -eu
[ $# -eq 3 ] || { echo "usage: $0 NAME light.png dark.png" >&2; exit 2; }
name=$1
shift

here=$(cd "$(dirname "$0")" && pwd)
out="$here/../screens"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

render() {
	mode=$1 shot=$2 bg=$3 bar=$4 edge=$5 entry=$6 icon=$7 dim=$8 url=$9 button=${10}
	# librsvg loads images next to the SVG, so the screen is linked by name.
	magick "$shot" -resize 1940x1212! -strip "$tmp/screen.png"
	sed -e 's|SCREEN|screen.png|g' -e "s|\"BAR\"|\"$bar\"|g" -e "s|\"EDGE\"|\"$edge\"|g" \
		-e "s|\"ENTRY\"|\"$entry\"|g" -e "s|\"ICON\"|\"$icon\"|g" -e "s|\"DIM\"|\"$dim\"|g" \
		-e "s|\"URL\"|\"$url\"|g" -e "s|\"BUTTON\"|\"$button\"|g" "$here/desktop.svg" > "$tmp/desktop.svg"
	rsvg-convert -w 2000 "$tmp/desktop.svg" -o "$tmp/desktop.png"
	magick "$tmp/desktop.png" -strip -quality 80 -define webp:method=6 -define webp:alpha-quality=90 "$out/$name-desktop-$mode.webp"
	magick "$tmp/desktop.png" -background "$bg" -alpha remove -alpha off -strip -quality 80 -interlace JPEG -sampling-factor 4:2:0 "$out/$name-desktop-$mode.jpg"
}

mkdir -p "$out"
# libadwaita's header bar, light and dark, as in GNOME Web.
#      mode  shot  page bg    bar       edge      entry     icons     host      domain    close
render light "$1" '#eaf0e8' '#ebebeb' '#d6d6d6' '#dbdbdb' '#2e2e2e' '#7a7a7a' '#2e2e2e' '#dbdbdb'
render dark  "$2" '#0e1712' '#303030' '#1f1f1f' '#3d3d3d' '#f2f2f2' '#9a9a9a' '#ffffff' '#454545'
ls -l "$out"/"$name"-desktop-*
