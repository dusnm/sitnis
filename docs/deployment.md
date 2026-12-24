# Deploying Sitniš

Sitniš runs as two containers: the app (the Go server with the web UI built
in) and Postgres. NGINX on the host sits in front of them and handles HTTPS.
The camera can only scan receipts over HTTPS, so a domain with a certificate
is required.

```
browser ──HTTPS──▶ NGINX (host) ──▶ 127.0.0.1:8080 ──▶ sitnis ──▶ db (Postgres 18)
```

## Requirements

- A Linux server (amd64 or arm64) with Docker Engine and the Compose plugin
  (`docker compose`).
- NGINX and certbot on the host.
- A domain name pointing at the server, here `sitnis.example.com`.
- About 1 GB of RAM and a few GB of disk. The retail price lists and the
  business register take a few hundred MB in the database.

## 1. Get the deployment files

The image is on Docker Hub as `dusnm1/sitnis`. The compose file, the
database schema and the NGINX config come from this repository, at the
release you deploy:

```sh
git clone --branch v1.7.0 https://github.com/dusnm/sitnis.git /opt/sitnis
cd /opt/sitnis
```

Compose only needs `docker/prod/` and `docker/provision/` (the schema),
so a copy of those two directories works too.

## 2. Configure

```sh
cp docker/prod/.env.example docker/prod/.env
chmod 600 docker/prod/.env
```

Fill in every secret with 32 random bytes. The two passwords are hex and
the two keys base64:

| Setting | What it is | Generate with |
|---|---|---|
| `POSTGRES_PASSWORD` | The database password. The app reaches Postgres only over Compose's internal network. | hex |
| `POWERSYNC_DB_PASSWORD` | A password for the replication role PowerSync (mobile sync) will use. The role is created now, even before PowerSync is deployed. | hex |
| `APP_SIGNING_KEY` | Signs session tokens. Changing it signs everyone out. | base64 |
| `APP_TOTP_KEY` | Encrypts two-factor secrets. **Losing it disables everyone's two-factor sign-in**: keep a copy somewhere other than the database backups. | base64 |
| `SITNIS_VERSION` | The release to run, e.g. `1.7.0`. Leaving it unset means `latest`. | |

```sh
head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; echo   # hex
head -c 32 /dev/urandom | base64                            # base64
```

Don't use base64 for `POSTGRES_PASSWORD`. Compose puts it unescaped into the
app's database URL (`postgres://sitnis:PASSWORD@db:5432/…`), and a `/` from
base64 breaks the URL, so the app can't connect. The keys must be base64:
the app expects exactly 32 bytes, encoded that way.

Or fill in all four at once:

```sh
hex() { head -c 32 /dev/urandom | od -An -tx1 | tr -d ' \n'; }
b64() { head -c 32 /dev/urandom | base64; }
sed -i -e "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=$(hex)|" \
  -e "s|^POWERSYNC_DB_PASSWORD=.*|POWERSYNC_DB_PASSWORD=$(hex)|" \
  -e "s|^APP_SIGNING_KEY=.*|APP_SIGNING_KEY=$(b64)|" \
  -e "s|^APP_TOTP_KEY=.*|APP_TOTP_KEY=$(b64)|" docker/prod/.env
```

Postgres stores its password when it first creates the database, so
changing `POSTGRES_PASSWORD` later doesn't change it. If you started with a
password the app couldn't use, and the database is still empty, start over
with `docker compose -f docker/prod/docker-compose.yml down -v`.

Optional settings:
- `SITNIS_PORT`: the port on 127.0.0.1 that NGINX connects to; default 8080.
- `APP_LOG_LEVEL`: `debug`, `info`, `warn` or `error`; default `info`.
- `APP_PRICE_REFRESH`: `off` disables the nightly retail price-list
  download; default `on`.
- `APP_TRUSTED_PROXIES`: by default, trusts NGINX reaching the app through
  Docker's network.
- `APP_MONTHLY_REPORTS`: `off` stops the monthly PDF reports; default `on`.
- `APP_CACHE`, `APP_CACHE_ENTRIES` and `APP_CACHE_TTL`: the app keeps
  Statistika's and Početna's reports, the budget's, the categories and the
  obligations in memory until the household's next change, for at most
  `APP_CACHE_TTL` (default `5m`), keeping up to `APP_CACHE_ENTRIES` of each
  (default `2000`). `APP_CACHE=off` turns it off. A change made outside the
  running app (a `sitnis` command, or straight in the database) shows once
  the TTL has passed. With more than one app container, keep it off: each
  container has a cache of its own.
- `APP_VAPID_PUBLIC_KEY`, `APP_VAPID_PRIVATE_KEY` and `APP_VAPID_SUBJECT`:
  push notifications on phones and desktops, e.g. "the monthly report is
  ready". Without them, notifications only show in the app's inbox. Make
  the key pair with `docker run --rm dusnm1/sitnis /bin/sitnis vapid-keys`
  and paste its two lines into `docker/prod/.env`. The subject is how a
  push service can reach you, as `mailto:you@example.com` or an `https://`
  URL. Keep the same keys afterwards: new ones turn off notifications on
  every device until each turns them on again.
- `APP_SMTP_*` and `APP_PUBLIC_URL`: email. See [Email](#email) below.
- `APP_OPERATOR_NAME`, `APP_OPERATOR_CONTACT` and `APP_OPERATOR_COUNTRY`:
  who runs this instance, shown on the app's privacy page (`/privacy`):
  your or your organization's name, an email or postal address for
  requests about personal data, and the country you're in, e.g.
  `Srbija`. Each is optional; without them the page says the instance is
  run by its administrator. See
  [Personal data and retention](#personal-data-and-retention).

### Email

With a mail server configured, Sitniš verifies addresses, resets forgotten
passwords and changes addresses by emailed links, and sends notification
emails: the monthly report with its PDF attached, security alerts (sign-in
on a new device, password and two-factor changes) and household changes.
Each user turns the notification emails on or off in Podešavanja →
Obaveštenja, or with the one-click unsubscribe link at the bottom of every
email; mail the account needs (verification, password reset) is always sent.
Without `APP_SMTP_HOST` the app sends no email and doesn't verify addresses.

**While email is on, new users must confirm their address before they can
use the app.** Accounts from before 0.0.19 count as confirmed. Accounts
made while email was off are asked to confirm once it's turned on.

| Setting | |
|---|---|
| `APP_SMTP_HOST` | The mail server, e.g. `smtp.example.com`. Empty turns email off. |
| `APP_SMTP_PORT` | Default 587. |
| `APP_SMTP_SECURITY` | `starttls` (the default; the server must offer it), `tls` (the default on port 465), or `none`, allowed only for a server on the same machine. |
| `APP_SMTP_USERNAME`, `APP_SMTP_PASSWORD` | Set both to sign in, or neither. |
| `APP_SMTP_FROM` | The sender, e.g. `Sitniš <sitnis@example.com>`. |
| `APP_PUBLIC_URL` | The site's address, e.g. `https://sitnis.example.com`, for links in emails. Required with `APP_SMTP_HOST`. |
| `APP_EMAIL_BLOCKED_DOMAINS`, `APP_EMAIL_ALLOWED_DOMAINS` | Registration refuses addresses at disposable-mail services (a bundled list: mailinator.com and thousands more), with or without email. Add domains to refuse, or exempt some, comma-separated. |

Send a test email after starting:

```sh
docker compose -f docker/prod/docker-compose.yml exec sitnis /bin/sitnis mail-test -to you@example.com
```

It prints the server's answer when sending fails. Mail is sent in the
background and retried for about a day when the server is unavailable.
Each email carries a `Resend-Idempotency-Key` header (its kind and queue
ID, the same on every retry), so with [Resend](https://resend.com) a retry
after a lost reply is never delivered twice; other servers ignore it.
For it to reach inboxes rather than spam, send from a domain whose SPF,
DKIM and DMARC records allow the mail server (your provider documents
them). When someone can't receive the verification email, confirm their
address by hand:

```sh
docker compose -f docker/prod/docker-compose.yml exec sitnis /bin/sitnis verify-email -email ana@example.com
```

## 3. Start

```sh
docker compose -f docker/prod/docker-compose.yml up -d
docker compose -f docker/prod/docker-compose.yml ps    # both should become healthy
```

**On the first start:**
- Postgres creates the schema from `docker/provision`. This happens only
  while its data volume is empty.
- The app fetches the NBS exchange rates right away, then once a day at
  08:05 Belgrade time. An amount in another currency converts at the list
  of its own day, so the app also fetches the lists of past days with
  spending that it doesn't have yet (about one a second; at most 500 days
  a run, the rest the next day). `sitnis refresh-rates -backfill` does the
  same at once, and `-from YYYY-MM-DD -to YYYY-MM-DD` fetches a range.
- It downloads the retail price lists and the business register in the
  background. These are used for automatic categories; the first download
  takes a few minutes, and later ones run nightly.
- On the 1st of each month at 06:00 it makes everyone's report of the
  month before: a PDF in the app's inbox, under the bell. A few minutes
  after each start it also makes any of last month's reports that are
  missing. `sitnis monthly-reports -month YYYY-MM` makes them by hand.

Follow the logs with `docker compose -f docker/prod/docker-compose.yml logs -f sitnis`.

## 4. NGINX and HTTPS

```sh
sed 's/sitnis.example.com/your.domain/' docker/prod/nginx.conf > /etc/nginx/conf.d/sitnis.conf
nginx -t && systemctl reload nginx
certbot --nginx -d your.domain
```

`docker/prod/nginx.conf` passes the client's address to the app and allows
16 MB requests, which profile photos need. It also has an optional rate
limit, commented out.

## 5. Create the first account

Registration is invite-only. Create the first invite from inside the
container:

```sh
docker compose -f docker/prod/docker-compose.yml exec sitnis \
  sitnis invite -url https://your.domain
```

Open the printed link and register. After that, members invite others
from **Podešavanja → Pozivnice**, and share expenses through
**Domaćinstvo**.

## Installing on phones

Sitniš installs as an app from the browser, over HTTPS: it gets a
home-screen icon, opens full screen and starts instantly.
- **Android (Chrome):** the menu's **Install app**, or the button in
  **Podešavanja → Aplikacija**.
- **iPhone and iPad (Safari):** **Share → Add to Home Screen**.

The installed app keeps only its own files on the phone, never expenses.
Without internet it still opens, stays signed in, and shows what can't be
loaded.

## Upgrading

```sh
cd /opt/sitnis
git fetch --tags && git checkout vX.Y.Z      # the new release's files
# set SITNIS_VERSION=X.Y.Z in docker/prod/.env
docker compose -f docker/prod/docker-compose.yml pull
docker compose -f docker/prod/docker-compose.yml up -d
```

Back up first (see below). `docker/provision` only runs on an empty
database, so it never changes an existing one. A release that changes the
schema says so in its release notes, with the SQL to run. That SQL is in
`docs/upgrade/`, one file per release; run it before starting the new image:

```sh
docker compose -f docker/prod/docker-compose.yml exec -T db \
  psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/0.0.5.sql
```

Upgrading from 0.0.4 needs `docs/upgrade/0.0.5.sql` (monthly reports,
notifications and push). Upgrading to 0.0.8 or later from an older
version needs `docs/upgrade/0.0.8.sql` (the secondary currency), and to
0.0.12 or later `docs/upgrade/0.0.12.sql` (category groups, and
learning categories from your choices), and to 0.0.17 or later
`docs/upgrade/0.0.17.sql` (a category group for receipts without items),
to 0.0.19 or later `docs/upgrade/0.0.19.sql` (email; existing accounts
are marked confirmed), to 0.0.20 or later `docs/upgrade/0.0.20.sql`
(expenses added for another household member), and to 1.0.0 or later
`docs/upgrade/1.0.0.sql` (personal data exports, account deletion, and
choosing which notifications reach the inbox), and to 1.1.0 or later
`docs/upgrade/1.1.0.sql` (splitting a bill among household members, and
announcing each release), and to 1.2.0 or later `docs/upgrade/1.2.0.sql`
(paying an expense in installments, with cheques or later, and cheque
reminders), and to 1.3.0 or later `docs/upgrade/1.3.0.sql` (themes, and an icons-only menu),
and to 1.5.0 or later `docs/upgrade/1.5.0.sql` (subscriptions, and
converting spending at the exchange rate of its own day).
Run the files in order, skipping those for versions you already have.

## Backups

Back up two things: the database and the `storage` volume, which holds the
profile photos and the monthly reports. Keep `docker/prod/.env`, or at
least `APP_TOTP_KEY`, somewhere else.

```sh
cd /opt/sitnis
# Database, in Postgres's custom format.
docker compose -f docker/prod/docker-compose.yml exec -T db \
  pg_dump -U sitnis -Fc sitnis > sitnis-$(date +%F).dump
# Profile photos and monthly reports.
docker run --rm -v sitnis_storage:/data:ro -v "$PWD":/backup debian:trixie-slim \
  tar czf /backup/storage-$(date +%F).tar.gz -C /data .
```

**Restoring** onto a fresh deployment, after step 3:

```sh
docker compose -f docker/prod/docker-compose.yml stop sitnis
docker compose -f docker/prod/docker-compose.yml exec -T db \
  pg_restore -U sitnis -d sitnis --clean --if-exists < sitnis-YYYY-MM-DD.dump
docker run --rm -v sitnis_storage:/data -v "$PWD":/backup debian:trixie-slim \
  tar xzf /backup/storage-YYYY-MM-DD.tar.gz -C /data
docker compose -f docker/prod/docker-compose.yml start sitnis
```

Use the same `APP_TOTP_KEY` as before, or two-factor sign-in stops
working.

## Personal data and retention

Running Sitniš for other people makes you the **controller** of their
personal data under Serbia's Law on Personal Data Protection (ZZPL) and,
for users in the EU, the GDPR. The app's privacy page (`/privacy`, linked
from O aplikaciji) tells users what is stored, why, where it goes and for
how long; this section is what it expects of you.

- **Name yourself.** Set `APP_OPERATOR_NAME`, `APP_OPERATOR_CONTACT` and
  `APP_OPERATOR_COUNTRY` in `docker/prod/.env` (see [Configure](#2-configure)),
  so users know whom to ask:

  ```sh
  APP_OPERATOR_NAME=Ana Anić
  APP_OPERATOR_CONTACT=privatnost@example.com
  APP_OPERATOR_COUNTRY=Srbija
  ```

- **Your email provider processes data for you.** With email on, the
  provider (e.g. Resend) receives users' addresses and the messages,
  monthly reports included. Accept its data processing agreement (DPA);
  most providers offer one in their terms or dashboard.
- **Rotate the access logs.** The app logs every request with the
  client's IP address and user ID. The Compose file limits each
  container's log to five files of 10 MB (Docker's `json-file` driver),
  the oldest overwritten:

  ```yaml
      logging:
        driver: json-file
        options:
          max-size: 10m
          max-file: "5"
  ```

  An installation from an older release gets this with the new release's
  files: after `git checkout` of the release, `docker compose -f
  docker/prod/docker-compose.yml up -d` recreates the containers with it,
  which also deletes their old, unlimited logs. If you keep your own
  Compose file, add the block to each service. NGINX's own access log
  holds IP addresses too; Debian's logrotate keeps it for 14 days.
- **Keep backups for a limited time,** at most 30 days, so that deleted
  accounts disappear from them too. For example, after each backup:

  ```sh
  find /opt/sitnis -maxdepth 1 -name 'sitnis-*.dump' -mtime +30 -delete
  find /opt/sitnis -maxdepth 1 -name 'storage-*.tar.gz' -mtime +30 -delete
  ```

  After restoring an older backup, users who deleted their account since
  are back: delete them again (and tell them).
- **What the app deletes itself:** expired sessions, sent mail after 30
  days, used or expired one-time links after 7 days, and downloadable
  copies of users' data after 7 days. Everything else is kept until users
  delete it or their account.
- **Users serve themselves.** A user downloads a ZIP of all their data on
  **Datoteke** and deletes their account, with everything in it, in
  **Podešavanja → Brisanje naloga**. Requests the app doesn't cover
  (correcting something they can't edit, an objection, a question) come to
  your `APP_OPERATOR_CONTACT`: answer within 30 days.
- **Files nothing refers to.** A crash between deleting a row and its
  file can leave a file behind in storage. List such files, and delete
  them, with:

  ```sh
  docker compose -f docker/prod/docker-compose.yml exec sitnis /bin/sitnis storage check
  docker compose -f docker/prod/docker-compose.yml exec sitnis /bin/sitnis storage check -delete
  ```

  Files changed in the last hour are skipped (`-min-age`), since a file is
  stored just before the row that refers to it.

## Troubleshooting

- **Compose won't start:** it names any secret missing from
  `docker/prod/.env`.
- **The app's container isn't healthy:** check
  `docker compose -f docker/prod/docker-compose.yml logs sitnis` for the
  startup error.
- **Sign-in works but the camera doesn't:** the site must be on HTTPS.
- **Every request appears to come from 172.x.x.x:** NGINX isn't sending
  `X-Real-IP`, or `APP_TRUSTED_PROXIES` doesn't include Docker's network.
- **Amounts in other currencies aren't converted:** the exchange rates
  haven't been fetched yet. The logs show when NBS can't be reached; failed
  fetches are retried every 30 minutes until noon.
- **Building the image yourself:** run `task build-image` from a checkout;
  it builds `dusnm1/sitnis:latest` for the local machine.
