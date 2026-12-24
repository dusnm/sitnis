# sitnis

A [sienna](https://github.com/dusnm/sienna) application.

## Development

```sh
sienna dev            # build, run, rebuild on change (reads .env)
sienna routes         # list routes
sienna new --help     # generate handlers, pages, middleware, authenticators
go test ./...
```

Or with [Task](https://taskfile.dev):

```sh
task envup            # start Postgres (docker/docker-compose.yml)
task envdown          # stop it
task seed             # load demo users (docker/seeds/users.json); task seed -- -if-empty
task run              # go run with .env loaded; `task run -- routes` for other commands
task build            # static binary in bin/sitnis, version from git describe
task fmt              # gofmt -w -s, and swag fmt for API annotations
task swagger          # regenerate docs/api/swagger.{json,yaml} from annotations
```

`.env` was generated with fresh secrets and is git-ignored; `.env.example`
documents every setting.

Registration is by invitation. Make an invite, register with its code,
then use the returned session token (or sign in as a demo user from
`task seed`):

```sh
go run . invite       # prints /register?invite=<code>
curl -s localhost:8080/api/v1/auth/register -H 'Content-Type: application/json' \
  -d '{"email":"ana@example.com","display_name":"Ana","password":"tajna lozinka","invite":"<code>"}'
curl -H "Authorization: Bearer <token>" localhost:8080/api/v1/me
```

## Receipt background jobs

A receipt expense is created from its QR code; `serve` then fetches the
seller and items from the Tax Administration portal in the background
(`pkg/services/receipts`: `Portal`, `FetchItems`, `Jobs`).

- The queue is in memory; the database is the record of what's left: a
  receipt expense (it has a `url`) without items. A sweep at start and
  every 10 minutes queues those again, so a restart loses nothing.
- Two workers; when the portal is unavailable a job is retried after 30 s,
  1, 2 and 4 minutes, then left for the next sweep. A receipt the portal
  doesn't know or marks invalid is logged and skipped until restart.
- Only `https://suf.purs.gov.rs/v/?vl=…` links are ever requested, whatever
  a user stored. Requests go through the cached HTTP client (receipts
  never change) with `User-Agent: sitnis/1.0`.
- Amounts are converted from the portal's decimals exactly (no floating
  point); a refund receipt's amounts are stored negative.

Bills and payment slips carry an NBS IPS QR code instead (`K:PR|V:01|…`).
The scan page reads those in the browser (`ui/src/lib/ips.ts`) and opens
the new expense form prefilled: the payee (first line of `N`) as merchant,
one item named from the purpose (`S`), and the amount (`I`). A payee
that names a utility (EPS, Infostan, a vodovod or toplana, JKP…) or a
telecom (Telekom, Yettel, A1, SBB…) suggests the item's category,
Komunalije i režije or Telefon i internet. The user
checks and saves it as an ordinary manual expense; account numbers,
payment codes and references are never stored.

## Automatic categories from retail price lists

Receipt items are categorized automatically from the price lists that
large retail chains must publish as open data (Pravilnik o uslovima,
sadržaju i načinu objavljivanja cenovnika, Sl. glasnik RS 76/2026). Every
product in them carries a barcode and one of 25 government categories.
New users start with those, sitnis's own categories for what the lists
don't cover (26-38: Odeća i obuća, Kuća, bašta i alat, Tehnika i kućni
aparati, Lekovi i apoteka, Knjige, štampa i školski pribor, Gorivo i
održavanje vozila, Duvan, Kafići i restorani, Sport i rekreacija, Igračke
i oprema za decu, Prevoz, Telefon i internet, Komunalije i režije; see
`pkg/taxonomy`) and Ostalo, so a receipt's items land in them as soon as
its details are fetched.

A list's category numbers are trusted only where their names agree with
the government codebook; a file numbering its own categories (say
`13;Rasveta`, where 13 is Brašno) is refused. An item is matched by its
barcode, or else by its normalized name (`pkg/productname`); a name in
several categories is left alone. Categories a user sets are never
overridden (`category_source` is `user`); automatic ones are
`price_list`.

`serve` keeps them current: every night at 04:00 Belgrade time (and two
minutes after start when no refresh finished in the last 26 hours) it
reads the catalog on data.gov.rs, downloads each chain's file only if its
server says it changed, imports it only if its content did, and then
categorizes items again (`pkg/services/pricerefresh`). A file that fails
is logged and retried the next night; the others go on. A Postgres
advisory lock keeps two servers from refreshing at once, and what each
run fetched is in `price_list_downloads` and `price_list_refreshes`.

- `APP_PRICE_REFRESH=off` turns the nightly refresh off.
- `sitnis refresh-prices` runs one now.
- The files live on the chains' own servers, linked from a public
  catalog, so downloads are https only, never to a private or loopback
  address, at most 200 MB and 10 minutes each.

When no price list knows an item, the shop can: a receipt's seller is
matched by name to the business register (APR open data,
`openapi.apr.gov.rs`, refreshed weekly by the same nightly job; `sitnis
refresh-prices -register` forces it), and a specialist shop's registered
activity (KD2025: clothing, pharmacy, bookshop, café, ...) gives the
category, stored with `category_source` `shop` (`pkg/shops`).
Supermarkets and fuel stations never count, and sole traders aren't in
the register. APR's server omits its intermediate certificate; the
fetcher carries it (`pkg/pricelists/fetch/certs`).

The price lists are published on the [Open Data Portal of the Republic of
Serbia](https://data.gov.rs/) by the retail chains under the Open Data
License of the Republic of Serbia (attribution required): data from
data.gov.rs, retail chains' price lists.

## Monthly reports and notifications

On the 1st of each month at 06:00 Belgrade time, `serve` makes every
user's report of the month before (`pkg/services/monthlyreports`). The
report is an A4 PDF: a summary page (total, comparison with the month
before, categories, shops, members, the largest items), then every
expense with its items. It covers the user's household, or only their own
expenses if they chose that in Podešavanja (`users.report_scope`).

- `pkg/pdfreport` lays the PDF out with `github.com/signintech/gopdf`
  (pure Go, MIT). It uses Noto Sans, embedded and subset into each file
  (SIL OFL, `pkg/pdfreport/fonts/OFL.txt`).
- The file goes to `APP_STORAGE_DIR`, and a row goes to `monthly_reports`
  (one per user and month). Users with no expenses in the month get none.
- Each start also makes last month's missing reports a few minutes later,
  e.g. after downtime over the 1st. A Postgres advisory lock keeps two
  servers from making them at once.
- `APP_MONTHLY_REPORTS=off` turns this off.
- `sitnis monthly-reports [-month YYYY-MM] [-user email] [-force]` makes
  them by hand. `-force` makes them again.

Each report is announced in the user's inbox: a `notifications` row,
shown under the bell next to the avatar. Notifications store a kind and
what they are about, and the app words them. With `APP_VAPID_*` set
(`sitnis vapid-keys`), each one is also sent as a Web Push to the browsers
that turned notifications on in Podešavanja (`push_subscriptions`, via
`github.com/SherClockHolmes/webpush-go`).

- A subscription lasts as long as the session it was made in.
- Pushes go only to the browsers' own push services: FCM, Mozilla, Apple
  and WNS.
- A subscription the push service reports gone (404 or 410) is deleted.
- The desktop app has no web push: while it's open, the web app checks
  the inbox each minute and the app shows what's new as a system
  notification (docs/desktop.md).

Users who turn it on get a reminder the day before one of their cheques
can be cashed (a `cheque_due` notification), sent daily at 09:00 Belgrade
time, and soon after a start later in the day. Each cheque is reminded
of once (`expense_installments.reminded_at`), and an advisory lock keeps
two servers from sending them at once. `sitnis cheque-reminders` sends
them by hand.

## Web UI

The web app lives in `ui/`: SvelteKit built as a static single-page app
(Svelte 5, TypeScript, no CSS framework), in Serbian (Latin). It talks only
to `/api/v1` and keeps the session token in `localStorage`, refreshing it
shortly before it expires.

```sh
task ui:install       # npm ci
task ui:dev           # Vite dev server on localhost:5173
task ui:check         # svelte-check and vitest
task ui:build         # ui/build/
```

The app serves the UI on `/` itself, so the API and UI share one origin.
In development (`APP_DEV=1`):

- with `APP_UI_DEV_URL=http://localhost:5173`, it proxies to the Vite dev
  server (run `task run` and `task ui:dev` side by side; hot reload goes
  through the proxy too);
- without it, it serves `ui/build/` (run `task ui:build` first), with the
  production Content-Security-Policy.

Open http://localhost:8080. To try it on a phone on the same network, set
`APP_ADDR=0.0.0.0:8080` and open http://<this machine's LAN address>:8080;
Vite stays on localhost, since everything goes through the app.

Browsers allow the camera only on HTTPS (or localhost), so scanning receipts
from a phone needs the app to serve HTTPS in development:

```sh
task dev:cert         # mkcert certificate for localhost and the LAN IP, in .cert/
mkcert -install       # once: trust mkcert's CA on this machine
```

Set `APP_TLS_CERT=.cert/dev.pem` and `APP_TLS_KEY=.cert/dev-key.pem` in `.env`
and open https://localhost:8080 (or https://<LAN address>:8080). On the phone,
install mkcert's CA once, `$(mkcert -CAROOT)/rootCA.pem`: on Android under
Settings → Security → Encryption & credentials → Install a certificate → CA
certificate; on iOS open it as a profile, install it, then enable it under
Settings → General → About → Certificate Trust Settings. Rerun `task dev:cert`
when the machine's LAN address changes. The CA's key stays in
`mkcert -CAROOT`; never share it. Scanning a receipt's QR code with the camera
needs a secure context: `localhost` in development, HTTPS in production.
The code is decoded in the browser, by ZXing (zxing-wasm, WebAssembly) in a
worker, or `BarcodeDetector` where the browser has one. Only the link is sent
to `POST /api/v1/receipts`. The camera keeps scanning, so a pile of receipts
goes in one after another; a photo of the receipt or the pasted link work
too. The worker's script is served with its own CSP, which adds
`'wasm-unsafe-eval'` (WebAssembly only, never JavaScript `eval`) so it can
compile the decoder; the page's policy stays without it.

In production it serves the built files from `APP_UI_DIR` (the Docker image
sets `/usr/share/sitnis/ui`; see Deployment), with the same
Content-Security-Policy: the page's inline scripts are allowed by hash,
worked out from `index.html`. Hashed build output (`/_app/immutable/`) is
cached for a year, everything else revalidated.

## Desktop app

`desktop/` is Sitniš za računar, for Linux, Windows and macOS, built with
[Tauri](https://tauri.app). It bundles only a small connect screen; once a
server is chosen, the window shows that server's own web app, so the
interface always matches the server. Downloads go to the Downloads
folder, other links open in the browser, and the scanner's camera works.
[docs/desktop.md](docs/desktop.md) covers installing, where it keeps its
files, and releasing.

```sh
task desktop:dev      # run it from source (needs Rust and WebKitGTK)
task desktop:test     # cargo fmt, clippy and tests
task desktop:build    # .deb and .rpm for this machine
task desktop:package -- X.Y.Z  # a desktop release: .deb, .rpm, Windows .exe, winget and Homebrew
```

## API documentation

The API is documented with [swag](https://github.com/swaggo/swag)
annotations on the handlers (general information in `main.go`). Run
`task swagger` after changing a handler or DTO; it writes a Swagger 2.0
spec to `docs/api/swagger.json` and `.yaml`, the API's public reference.
With `APP_DEV=1` the server shows it in Swagger UI at `/swagger/` (spec at
`/swagger/doc.json`), read from disk so a regenerated spec shows without a
rebuild; outside development `/swagger/` is a 404. swag is pinned in
`go.mod` as a tool (`go tool swag`).

- Response bodies are shown as `Envelope` composed with their payload,
  matching sienna's `{"data": ...}`; errors are `Problem`
  (application/problem+json) with a `code`.
- `pkg/dto/apidoc` mirrors sienna's envelope and problem shapes for swag;
  keep it in step if sienna changes them.
- New routes need an `@Router` annotation, or they are missing from the
  spec.

## Authentication

- Passwords are hashed with Argon2id; each hash is stored with its salt and
  parameters and upgraded on login when the defaults change.
- Logins return a session token: a 15-minute Ed25519-signed JWT tied to a
  row in `sessions` (the User-Agent header as sent, and the IP). The
  session list parses the header into app, browser, OS and device for
  display (uasurfer); Sitniš apps send
  `User-Agent: Sitnis/<version> (<OS> <version>; <device model>)`. The API checks the row on every
  request, so revoking a session is immediate. `POST /api/v1/auth/refresh`
  with the current token, even an expired one, renews it while the 30-day
  session lasts; a replaced token stops working. `serve` deletes expired
  sessions at start and then hourly.
- TOTP (RFC 6238, 6 digits, 30 s) is optional, with SHA-1 by default and
  SHA-256 on request (some authenticator apps only do SHA-1). Codes can't
  be reused, and secrets are encrypted with `APP_TOTP_KEY`.
- With TOTP on, login has two steps. `POST /api/v1/auth/login` (password)
  answers 202 with `totp_required` and a pending token, and creates an
  unverified session (`sessions.verified = false`) that expires in 5
  minutes. `POST /api/v1/auth/login/totp` with that token and a code
  verifies the session and returns a session token. The pending token is
  opaque (`<session ID>.<random secret>`, only its hash is stored), not a
  JWT, so PowerSync can't accept it; the API only accepts verified
  sessions. 5 wrong codes end the pending session.
- Failed logins are limited per email (5 per 15 minutes), and the auth
  endpoints per client IP (20 a minute).
- Changing the password needs the current one and, with TOTP on, a code;
  other sessions are signed out.

### Invites

Accounts are made by invitation only. A registration link
(`/register?invite=<code>`) carries a random 22-character code; only its
SHA-256 is stored, so the link is shown once (Settings → Pozivnice, or
`POST /api/v1/invites`). Each user may issue 10: a used invite counts for
good, and revoking an unused one gives it back. Invites don't expire. The
invite is used in the same transaction that creates the account.

The first account, or any outside a user's limit, comes from the server:

```sh
sitnis invite -n 3 -url https://sitnis.example.com
```

prints three links made by no user. (`task seed` creates the demo accounts
without invites.)

### Profile photos

`PUT /api/v1/profile/photo` takes the picture itself as the body: JPEG,
PNG, WebP or HEIF/HEIC (as iPhones take them), at most 15 MiB and 40
megapixels. The format is read from the bytes, never the name or
Content-Type. The picture is decoded (HEIC by `github.com/gen2brain/h265`,
pure Go and MIT; libheif-based decoders would need cgo or are AGPL) with
limits on size, time and concurrency, turned upright, cropped to its
centered square and re-encoded as a new 512×512 JPEG, so nothing of the
original (EXIF, GPS, trailing bytes) is kept. Photos are stored under
`APP_STORAGE_DIR` (`var/storage` in development) and served to their owner
and household members only (`GET /api/v1/users/{id}/photo`).

PowerSync accepts the same tokens. In its `service.yaml`:

```yaml
client_auth:
  jwks_uri: http://<sitnis host>/.well-known/jwks.json
  audience: [sitnis-powersync]   # APP_POWERSYNC_AUDIENCE
```

A revoked session keeps syncing until its token expires (at most 15
minutes), since PowerSync only sees the token.

## Database

Postgres runs in Docker for local development:

```sh
docker compose -f docker/docker-compose.yml up -d     # start (task envup)
docker compose -f docker/docker-compose.yml down      # stop, keep data (task envdown)
docker compose -f docker/docker-compose.yml down -v   # stop and delete data
```

`APP_DATABASE_URL` in `.env` points at it. `sienna dev` refuses to start
until the database is reachable, and `/healthz` reports `database` when it
goes away.

`docker/provision/` runs when the data volume is first created (run
`down -v` to provision again):

- `01-schema.sql` creates the schema, shaped after a fiscal receipt:
  `users` (email, display name, optional photo key into file storage),
  `auth` (one row per user: Argon2id password hash, salt
  and parameters, encrypted TOTP key), `categories`, `expenses` (one per
  receipt) and `expense_items`.
- `02-powersync.sh` sets the database up as a
  [PowerSync](https://docs.powersync.com) source: `powersync_role` and the
  `powersync` publication, limited to the tables clients sync. `users`
  and `auth` are never published. PowerSync connects with
  `postgres://powersync_role:powersync@localhost:5432/sitnis`.

### Debugging in Zed

`.zed/debug.json` has a "sitnis serve" configuration (`debugger: start`,
F4) that runs `serve` under Delve, which Zed downloads and manages itself
(in `~/.local/share/zed/debug_adapters/Delve`). Delve
has no env-file option, so the configuration sets `APP_ENV_FILE=.env` and
the app loads that file itself at startup; variables set in the
configuration's `env` win over `.env` (e.g. `APP_ADDR` for another port).

### Demo data

`task seed` loads `docker/seeds/`: the accounts in `users.json` (all with
the password `correct horse battery staple`; some with TOTP, whose
`otpauth://` links it prints for an authenticator app), then any `.sql`
files in name order, each in its own transaction. Accounts go through the
auth service, so passwords are hashed and TOTP keys sealed with the app's
own settings (`APP_TOTP_KEY` must be set). Running it again resets the
accounts. It only runs with `APP_DEV=1`, and records success in
`seed_state`; `-if-empty` skips a database that was already seeded.

`go test ./...` skips tests that need the database. To check that model
types match the schema, run them against the provisioned database:

```sh
SITNIS_TEST_DATABASE_URL=postgres://sitnis:sitnis@localhost:5432/sitnis go test ./pkg/models
```

## Layout

```
main.go              embeds the API docs (docs/api), runs cmd
cmd/                 serve, seed, invite, refresh-prices, refresh-rates, monthly-reports, cheque-reminders, vapid-keys, routes, …
pkg/config           environment configuration
pkg/container        service construction and shutdown
pkg/app              middleware stack and routes (`// sienna:routes` marks where `sienna new` adds routes)
pkg/identity         authenticators and principals
pkg/handlers/...     handlers, one package per feature; handlererrors maps domain errors to HTTP
pkg/dto/...          request/response types, one package per domain
pkg/services/...     business logic, one package per service; no HTTP
pkg/repositories/... hand-written SQL with pgx; scoped by household (or the user's session)
pkg/models           domain types (IDs are UUIDv7, amounts in minor units)
pkg/productname      receipt item name normalization (plain functions)
pkg/verificationurl  decodes a receipt verification URL's vl payload (plain functions)
pkg/storage          file storage interface; local disk in pkg/storage/local
pkg/photos           decodes uploaded photos into 512×512 JPEGs (JPEG, PNG, WebP, HEIC)
pkg/rates            NBS middle-rate lists (rates/nbs) and exact currency conversion
pkg/ui               serves the web UI (proxy to Vite in development, or the built files)
ui/                  the web UI (SvelteKit)
desktop/             the desktop app (Tauri): connect screen and Rust shell
packaging/           Linux metadata, the Flatpak manifest and the AUR package
docker/              local Postgres (docker-compose), its provisioning scripts, and docker/prod/ for production
```

## Deployment

Sitniš ships as one Docker image, [`dusnm1/sitnis`](https://hub.docker.com/r/dusnm1/sitnis):
the server, with the web UI built in. `docker/prod/docker-compose.yml`
runs it with Postgres, and NGINX on the host handles HTTPS in front of it.
A fresh deployment fetches the exchange rates, the price lists and the
business register by itself; the first account comes from `sitnis invite`.

[docs/deployment.md](docs/deployment.md) has the step-by-step guide:
configuration, NGINX and HTTPS, the first account, upgrades, and backups.
`docker/prod/sitnisctl` does them on a server. It installs, and it upgrades
with a backup, the release's database changes (`sitnis migrate`), a health
check and rollback. It also makes encrypted borg backups, optionally to
BorgBase.

CI (`.github/workflows`) runs the Go tests against Postgres, the UI's
checks, an API-docs and upgraded-schema check, and an image build on every
push and pull request. A `vX.Y.Z` tag publishes the image and the GitHub
release, then deploys over SSH after approval and publishes the website
(sitnis.rs) once every release it links to is out. See
[docs/releasing.md](docs/releasing.md).

```sh
task build-image                # dusnm1/sitnis:latest, for this machine
task release:prepare -- X.Y.Z   # the release commit and tag; pushing the tag publishes it
task release-image              # by hand, at a release tag: amd64 and arm64, pushed as :X.Y.Z and :latest
```

## License

Sitniš is free software under the [MIT License](LICENSE), © 2026 Dušan
Mitrović ([@dusnm](https://github.com/dusnm)).

It is built on open-source components under their own licenses, among them
[sienna](https://github.com/dusnm/sienna) (LGPL-3.0), pgx, golang-jwt,
http-swagger, gen2brain/h265, Svelte/SvelteKit and vokativ-js (MIT, its
rules and dictionary adapted in `ui/src/lib/vocative.ts`), excelize and the
Go `x/` packages (BSD-3-Clause), zxing-wasm (MIT), and uasurfer and ZXing-C++
(Apache-2.0). The
web UI's About page (`/about`) lists them.

Data it uses comes with attribution: exchange rates from the National Bank
of Serbia (official middle rate), retail price lists from the Open Data
Portal of the Republic of Serbia (data.gov.rs, Open Data License), and
business activities from the Serbian Business Registers Agency (APR).
