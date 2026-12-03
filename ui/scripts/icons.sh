#!/bin/sh
# Renders the app icons (static/icons/) from static/logo.svg. The PNGs are
# committed, so builds need no SVG tools; run this after changing the logo.
# Needs rsvg-convert (librsvg) and ImageMagick.
set -eu
cd "$(dirname "$0")/.."

logo=static/logo.svg
out=static/icons
bg='#111412' # the dark theme's --bg (src/app.css)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

# The coin on transparency, for browsers and Android's plain icons.
rsvg-convert -w 192 -h 192 "$logo" -o "$out/icon-192.png"
rsvg-convert -w 512 -h 512 "$logo" -o "$out/icon-512.png"

# Maskable: the coin (86% of the logo's box) about 78% wide on a solid
# background, inside the circle of 80% that Android's masks all keep.
rsvg-convert -w 460 -h 460 "$logo" -o "$tmp/coin-460.png"
magick -size 512x512 "xc:$bg" "$tmp/coin-460.png" -gravity center -composite -depth 8 -strip "$out/maskable-512.png"

# iOS fills transparency with black and rounds the corners itself.
rsvg-convert -w 170 -h 170 "$logo" -o "$tmp/coin-170.png"
magick -size 180x180 "xc:$bg" "$tmp/coin-170.png" -gravity center -composite -depth 8 -strip "$out/apple-touch-icon.png"
