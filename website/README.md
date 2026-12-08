# sitnis.rs

The site for [sitnis.rs](https://sitnis.rs): a static brochure page and an installation guide, each in Serbian (the default) and English, in the app's design language (the colors and type of `ui/src/app.css` with its default teal accent, light and dark following the system, the coin logo). There's no build step, JavaScript, web font or outside request.

- `index.html` (Serbian, the default) and `en/index.html` (English): the brochure page, linked to each other with `hreflang`. Keep the two in step.
- `instalacija/index.html` (Serbian, the default) and `en/installation/index.html` (English): how to run Sitniš with Docker or by hand, linked to each other with `hreflang`. Keep them in step with each other and with `docs/deployment.md`, and update the release in their `git clone --branch` commands with each release.
- `privatnost/index.html` (Serbian, the default) and `en/privacy/index.html` (English): the privacy notice for the software in general (each instance's own is the app's `/privacy` page, naming its operator), linked from every page's footer and to each other with `hreflang`. Keep them in step with each other, the app's page (`ui/src/routes/privacy/+page.svelte`) and the retention periods in the code.
- `style.css`: the styles of all pages.
- Icons: [Lucide](https://lucide.dev)'s (ISC License, © Lucide Contributors), the same set as the app, pasted inline from `ui/node_modules/@lucide/svelte/dist/icons/<name>.svelte` (the `node` list, each entry an SVG element). `style.css` gives them their stroke.
- `og-sr.jpg`, `og-en.jpg`: the 1200×630 link-preview images (OpenGraph and Twitter tags on every page): the coin, the name, a tagline and the light desktop shot. Made by `mockup/build-og.sh` from `mockup/og.svg`; run it after `build-desktop.sh`, since it uses that shot.
- `logo.svg`, `favicon.svg`, `icons/apple-touch-icon.png`: copies from `ui/static/`. Copy them again if the logo changes.
- `screens/desktop-{light,dark}.{webp,jpg}`: the hero's picture on screens wider than 860 px, the app's home page in a GNOME Web (Epiphany) window, in libadwaita's light or dark style. They're made by `mockup/build-desktop.sh` from `mockup/desktop.svg` and two screenshots of the home page at 1280×800 (2× gives 2560×1600), taken the same way as the phone's below. Run `website/mockup/build-desktop.sh light.png dark.png`.
- `screens/phone-{light,dark}.{webp,jpg}`: the hero's picture on narrower screens, the app's home page in a Galaxy S25 Ultra, light or dark following the visitor's system. One `<picture>` picks the desktop or phone version by width, light or dark by the system, and WebP or JPEG by browser support, so each visitor downloads one image. The phone images are made by `mockup/build.sh` from `mockup/phone.svg` and two screenshots, light and dark:
  - take the screenshots of the app's home page at the phone screen's exact shape, 412×848 CSS pixels (3.5× gives 1442×2968), with the default teal accent ("Tirkizna"), as on the site. The `sitnis_ui=16.system.teal` cookie sets it on a device the app hasn't seen; emulate `prefers-color-scheme` for the dark shot. These were taken with headless Chromium at `/home?scope=household`, signed in as a demo user sharing a household with a second one, with made-up expenses split between them and EUR as the demo user's second currency (the header's RSD/EUR switch). The two avatars are Unsplash photos (Unsplash License: `photo-1580489944761-15a19d654956` and `photo-1568602471122-7832951cc4c5` on images.unsplash.com), never real users' photos. The expenses, the photos, the temporary household and the screenshot browser's device settings were removed afterwards;
  - run `website/mockup/build.sh light.png dark.png`. It needs `rsvg-convert` and ImageMagick, renders at 3× the shown 320 px, and flattens onto the page's background;
  - the phone frame is a supplied S25 Ultra mockup SVG (titanium pink-gold, originally "by CozyDigital"). **Confirm its license allows use on a public site before publishing.**

The brochure's buttons lead to the installation guide; the site doesn't link to a hosted app.

## Preview

```sh
python3 -m http.server 18098 --directory website
```

Paths are absolute (`/style.css`), so the site must be served from a domain's root.

## Serving with NGINX

[`sitnis-website.example.conf`](sitnis-website.example.conf) is a complete config:
- HTTP and `www.sitnis.rs` redirect to `https://sitnis.rs`;
- HTTP/2, a strict Content-Security-Policy (the site's own styles and images only), HSTS and the usual security headers;
- pages are revalidated on every load, while styles and images are cached for a day;
- the site's sources (`mockup/`, this README and the config) aren't served.

```sh
sudo cp website/sitnis-website.example.conf /etc/nginx/sites-available/sitnis-website.conf
sudo ln -s /etc/nginx/sites-available/sitnis-website.conf /etc/nginx/sites-enabled/
rsync -a --delete --exclude README.md --exclude mockup --exclude '*.conf' website/ server:/var/www/sitnis.rs/
sudo certbot certonly --nginx -d sitnis.rs -d www.sitnis.rs
sudo nginx -t && sudo systemctl reload nginx
```

Get the certificate before enabling the HTTPS server blocks, or comment them out for certbot's first run: NGINX won't start with certificate files that don't exist yet. It needs NGINX 1.25.1 or later, for `http2 on`.
