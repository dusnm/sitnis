# sitnis.rs

The site for [sitnis.rs](https://sitnis.rs): a static brochure page and an installation guide, each in Serbian (the default) and English, in the app's design language (the colours of `ui/src/app.css`'s default theme, Sitniš, with its teal accent, light and dark; the coin logo). There's no build step, web font or outside request; one small script, `site.js`, is optional.

- `index.html` (Serbian, the default) and `en/index.html` (English): the brochure page, linked to each other with `hreflang`. Keep the two in step.
- `instalacija/index.html` (Serbian, the default) and `en/installation/index.html` (English): how to run Sitniš with Docker or by hand, linked to each other with `hreflang`. Keep them in step with each other and with `docs/deployment.md`; `task release:prepare` updates the release they name.
- `privatnost/index.html` (Serbian, the default) and `en/privacy/index.html` (English): the privacy notice for the software in general (each instance's own is the app's `/privacy` page, naming its operator), linked from every page's footer and to each other with `hreflang`. Keep them in step with each other, the app's page (`ui/src/routes/privacy/+page.svelte`) and the retention periods in the code.
- `style.css`: the styles of all pages. Its palette copies the Sitniš theme's colours and teal from `ui/src/app.css`; `ui/src/lib/themes.test.ts` fails when they drift apart, so change both together.
- `site.js`: loaded in every page's `<head>`, before the page is drawn. It applies light, dark or the system's look, picked in the header's Izgled menu (kept in `localStorage`), colours the browser's bar to match, sets `data-os` on `<html>` (windows, linux, mac or other, from the user agent) so the desktop section offers that system's build first, and starts the gallery on the phone shots on narrow screens. Without it the site follows the system's light or dark, the menu stays hidden and every desktop build is listed.
- The desktop app's downloads link straight to the files of its `desktop-vX.Y.Z` GitHub release (GitHub's "latest" link points at the server's release). `task desktop:version -- X.Y.Z` updates the version in both home pages along with the app; `task desktop:release` uploads the files, then publishes the site.
- Icons: [Lucide](https://lucide.dev)'s (ISC License, © Lucide Contributors), the same set as the app, pasted inline from `ui/node_modules/@lucide/svelte/dist/icons/<name>.svelte` (the `node` list, each entry an SVG element). `style.css` gives them their stroke.
- `og-sr.jpg`, `og-en.jpg`: the 1200×630 link-preview images (OpenGraph and Twitter tags on every page): the coin, the name, a tagline and the light desktop shot of the home screen. Made by `mockup/build-og.sh` from `mockup/og.svg`; run it after `build-desktop.sh home`, since it uses that shot.
- `logo.svg`, `favicon.svg`, `icons/apple-touch-icon.png`: copies from `ui/static/`. Copy them again if the logo changes.
- `screens/NAME-{desktop,phone}-{light,dark}.{webp,jpg}`: the app's screens, for the hero (`home`) and the gallery (`budget`, `scan`, `stats`, `obligations`, `expense`). Desktop shots sit in a GNOME Web (Epiphany) window in libadwaita's light or dark style, phone shots in a Galaxy S25 Ultra. Each picture comes light and dark; CSS shows the one for the page's mode and the other, loaded lazily, isn't downloaded. The WebPs are transparent, so their corners and shadows sit on the page in light or dark; the JPEGs (for browsers without WebP) are flattened onto the Sitniš theme's background. To make them:
  - take two screenshots of each screen, light and dark, in the app's default look (Sitniš theme, teal accent: the `sitnis_ui=16.system.teal.sitnis.labels` cookie sets it on a device the app hasn't seen; emulate `prefers-color-scheme` for the dark one). Desktop: 1280×800 CSS pixels at 2× (2560×1600). Phone: the phone screen's exact shape, 412×848 CSS pixels at 3.5× (1442×2968). The current ones were taken with headless Chromium (its DevTools protocol) at `/home?scope=household`, `/scan`, `/stats?scope=household`, `/obligations?tab=pretplate` (the Netflix group opened), a split receipt and `/household/budget` (a 28.000 RSD December budget split by group, one group locked and one over), signed in as a seeded demo user sharing a household with a second one, with made-up expenses, subscriptions and an instalment plan created through the API. The avatars are initials: never real users' photos. The dev database was restored from a backup afterwards;
  - run `website/mockup/build-desktop.sh NAME light.png dark.png` and `website/mockup/build.sh NAME light.png dark.png` for each screen. They need `rsvg-convert` and ImageMagick;
  - the phone frame is a supplied S25 Ultra mockup SVG (titanium pink-gold, originally "by CozyDigital"). **Confirm its license allows use on a public site before publishing.**

The brochure's buttons lead to the installation guide; the site doesn't link to a hosted app.

## Preview

```sh
python3 -m http.server 18098 --directory website
```

Paths are absolute (`/style.css`), so the site must be served from a domain's root.

## Publishing

[`website.yml`](../.github/workflows/website.yml) publishes `main`'s site
after each server release, after a push that changes `website/`, and when
`task desktop:release` finishes. It publishes only when every release the
pages link to is out (`.github/scripts/website-check.sh`): the install
guide's server release and the desktop files. A site that names an
unreleased version waits for that release, so the install guide and the
downloads never run ahead of what's published. It rsyncs as the steps
below do, with a key that can only write into the site's folder. The
one-time setup is in [docs/releasing.md](../docs/releasing.md#website).
`gh workflow run website.yml` publishes by hand.

## Serving with NGINX

[`sitnis-website.example.conf`](sitnis-website.example.conf) is a complete config:
- HTTP and `www.sitnis.rs` redirect to `https://sitnis.rs`;
- HTTP/2, a strict Content-Security-Policy (the site's own script, styles and images only), HSTS and the usual security headers;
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
