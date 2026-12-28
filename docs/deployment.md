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
database schema, the NGINX config and `sitnisctl`, which installs,
upgrades and backs up the server, come from this repository, at the
release you deploy. Unpack the release's `docker/prod` and
`docker/provision` as `prod/` and `provision/`:

```sh
sudo mkdir -p /usr/local/docker/sitnis && cd /usr/local/docker/sitnis
curl -fsSL https://github.com/dusnm/sitnis/archive/refs/tags/v1.12.0.tar.gz |
  sudo tar -xz --strip-components=2 sitnis-1.12.0/docker/prod sitnis-1.12.0/docker/provision
```

The commands below run in `/usr/local/docker/sitnis`. Any other directory
works the same way. A git checkout works too, from its `docker/`
directory.

**The short way:** `sitnisctl install` does steps 2 to 5. It generates
the secrets, starts the containers, sets up NGINX and HTTPS for your
domain, and prints the first invite:

```sh
sudo prod/sitnisctl install --domain sitnis.example.com
```

Then set up [backups](#backups). Settings beyond the secrets (email, who
runs the instance) go in `prod/.env` afterwards. Apply them with
`sudo docker compose -f prod/docker-compose.yml up -d`. The steps below
are what `install` does, for doing them yourself or changing what it
chose.

## 2. Configure

```sh
cp prod/.env.example prod/.env
chmod 600 prod/.env
```

Fill in every secret with 32 random bytes. The two passwords are hex and
the two keys base64:

| Setting | What it is | Generate with |
|---|---|---|
| `POSTGRES_PASSWORD` | The database password. The app reaches Postgres only over Compose's internal network. | hex |
| `POWERSYNC_DB_PASSWORD` | A password for the replication role PowerSync (mobile sync) will use. The role is created now, even before PowerSync is deployed. | hex |
| `APP_SIGNING_KEY` | Signs session tokens. Changing it signs everyone out. | base64 |
| `APP_TOTP_KEY` | Encrypts two-factor secrets. **Losing it disables everyone's two-factor sign-in**: keep a copy somewhere other than the database backups. | base64 |
| `SITNIS_VERSION` | The release to run, e.g. `1.12.0`. Leaving it unset means `latest`. | |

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
  -e "s|^APP_TOTP_KEY=.*|APP_TOTP_KEY=$(b64)|" prod/.env
```

Postgres stores its password when it first creates the database, so
changing `POSTGRES_PASSWORD` later doesn't change it. If you started with a
password the app couldn't use, and the database is still empty, start over
with `docker compose -f prod/docker-compose.yml down -v`.

Optional settings:
- `SITNIS_PORT`: the port on 127.0.0.1 that NGINX connects to; default 8080.
- `APP_LOG_LEVEL`: `debug`, `info`, `warn` or `error`; default `info`.
- `APP_LOG_DIR`: where the app also keeps its log and its audit log, in
  files that outlive the container (`app.jsonl` and `audit.jsonl`, each
  five of up to 10 MB, none older than 14 days), for the admin page's
  **Dnevnik** and **Revizija**; default `/var/log/sitnis`, on the `logs`
  volume, which backups leave out. Empty keeps both in Docker's log only.
- `APP_BACKUP_REPORT`: the report of the [backups](#backups) that
  `sitnisctl` writes after each one, for the admin page's **Rezervne
  kopije**; default `/var/lib/sitnis-backups/report.json`, on the
  `backups` volume, which the app only reads. Empty hides the report.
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
  and paste its two lines into `prod/.env`. The subject is how a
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
docker compose -f prod/docker-compose.yml exec sitnis /bin/sitnis mail-test -to you@example.com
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
docker compose -f prod/docker-compose.yml exec sitnis /bin/sitnis verify-email -email ana@example.com
```

## 3. Start

```sh
docker compose -f prod/docker-compose.yml up -d
docker compose -f prod/docker-compose.yml ps    # both should become healthy
```

**On the first start:**
- Postgres creates the schema from `provision/`. This happens only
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

Follow the logs with `docker compose -f prod/docker-compose.yml logs -f sitnis`.

## 4. NGINX and HTTPS

```sh
sed 's/sitnis.example.com/your.domain/' prod/nginx.conf > /etc/nginx/conf.d/sitnis.conf
nginx -t && systemctl reload nginx
certbot --nginx -d your.domain
```

`prod/nginx.conf` passes the client's address to the app and allows
16 MB requests, which profile photos need. It also has an optional rate
limit, commented out.

## 5. Create the first account

Registration is invite-only. Create the first invite from inside the
container:

```sh
docker compose -f prod/docker-compose.yml exec sitnis \
  sitnis invite -url https://your.domain
```

Open the printed link and register. After that, members invite others
from **Podešavanja → Pozivnice**, and share expenses through
**Domaćinstvo**.

### Administrators

Make your account an administrator to get the **Administracija** page
(in the menu, above Podešavanja): the server's release, schema, live memory, storage and
features; accounts, households and invites; outgoing mail and push;
the background jobs; the app's log; and the audit log (sign-ins,
password and two-factor changes, accounts, households, invites, and
every administrator request). Only this command, on the
server, makes one:

```sh
docker compose -f prod/docker-compose.yml exec sitnis sitnis admin grant you@example.com
docker compose -f prod/docker-compose.yml exec sitnis sitnis admin list
docker compose -f prod/docker-compose.yml exec sitnis sitnis admin revoke you@example.com
```

Turn on two-factor sign-in for an administrator's account
(**Podešavanja → Bezbednost**); `grant` warns when it's off. The page
lets administrators sign a user out of every device, send failed mail
again (after an SMTP outage, say) and run the exchange rate or price
list refresh at once. It shows accounts and counts, never a household's
expenses, amounts, shops or items, and every request to it is in the
audit log.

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
sudo prod/sitnisctl upgrade          # the latest release
sudo prod/sitnisctl upgrade 1.8.0    # or a given one
```

It does, in order:

1. It downloads the release's files and pulls its image, while the old
   release keeps serving.
2. It backs up the database and stored files with borg, as
   `pre-upgrade-X.Y.Z`, so [backups](#backups) must be set up first. No
   plain copy of the database is left on the disk: the SQL dump borg reads
   is in `backups/` (readable by root alone) only while the backup runs.
3. It stops the app and runs `sitnis migrate` with the new image. That
   applies the database changes (`docs/upgrade/X.Y.Z.sql`) of every release
   you don't have yet, in order, each once. `schema_migrations` records
   them.
4. It installs the new files, sets `SITNIS_VERSION` in `prod/.env`, and
   starts the app.
5. It waits for the app to be healthy and to serve the new release. If it
   doesn't, or the migration fails, it puts the old release and its files
   back. When the database is as it was (the migration failed at once, or
   the release had no database changes), the old release starts again.
   Otherwise the app stays stopped, and the database is restored by hand
   with `rollback`.

Your own files stay: `prod/.env`, `prod/sitnisctl.conf`,
`prod/borg-passphrase` and `backups/`. `sudo prod/sitnisctl rollback`
returns to the release before the last upgrade. If the database has
changed since, it restores it from that upgrade's `pre-upgrade-X.Y.Z`
backup in the local repository; changes made since that upgrade are lost.
It reads the backup before stopping anything. Without
`prod/borg-passphrase` on the server, borg asks for the passphrase (or
takes it from `BORG_PASSPHRASE`), as `restore` and `backups` do. The
upgrade backup is pruned with the others after 30 days. `sudo prod/sitnisctl
status` shows the release, its health, the database changes it has, and
the last backup.

The app won't start on a database that is missing a change built into
it. The log says so, and `sitnis migrate` fixes it.

**Upgrading from 1.7.x or older for the first time:** get `sitnisctl` from
the new release, then upgrade with it as usual:

```sh
cd /usr/local/docker/sitnis
curl -fsSL https://github.com/dusnm/sitnis/archive/refs/tags/v1.12.0.tar.gz |
  sudo tar -xz --strip-components=2 sitnis-1.12.0/docker/prod/sitnisctl
sudo prod/sitnisctl upgrade
```

Before 1.8.0 the database didn't record its changes. `sitnis migrate`
takes the last release the server ran (it remembers it, to announce each
release once) as the database's version, and applies the changes after
it. If the database was never upgraded to that release's schema, pass
the release it has instead:

```sh
sudo docker compose -f prod/docker-compose.yml run --rm sitnis /bin/sitnis migrate -baseline 1.6.0
```

**Upgrading from CI:** the repository's `deploy` workflow can run
`sitnisctl upgrade` over SSH after each release, with a key that can do
nothing else; see [releasing.md](releasing.md#deploying).

### Upgrading by hand

Without `sitnisctl`:

```sh
cd /usr/local/docker/sitnis
# a backup first (see Backups)
curl -fsSL https://github.com/dusnm/sitnis/archive/refs/tags/vX.Y.Z.tar.gz |
  sudo tar -xz --strip-components=2 sitnis-X.Y.Z/docker/prod sitnis-X.Y.Z/docker/provision
# set SITNIS_VERSION=X.Y.Z in prod/.env
sudo docker compose -f prod/docker-compose.yml pull
sudo docker compose -f prod/docker-compose.yml stop sitnis
sudo docker compose -f prod/docker-compose.yml run --rm sitnis /bin/sitnis migrate
sudo docker compose -f prod/docker-compose.yml up -d
```

`sitnis migrate -status` lists the changes a database has and the ones it
still needs; `-dry-run` shows what it would apply. `provision/` only runs
on an empty database, so it never changes an existing one.

## Backups

Back up two things: the database and the `storage` volume, which holds the
profile photos, the monthly reports and data exports. `sitnisctl` puts
both into an encrypted [borg](https://www.borgbackup.org) repository, on
the server and optionally at [BorgBase](https://www.borgbase.com) (or any
borg server), so a copy survives losing the server.

```sh
sudo apt install borgbackup
sudo prod/sitnisctl borg-init      # the repository, in backups/borg
sudo prod/sitnisctl timers         # a daily backup at 03:30 (systemd)
sudo prod/sitnisctl backup         # one now
sudo prod/sitnisctl backups        # what there is
```

`borg-init` generates the repository's passphrase in `prod/borg-passphrase`
and exports its key to `backups/borg-key.txt`. **Keep both, and
`prod/.env`, somewhere other than the server**, e.g. a password manager.
Without them no backup can be read. `prod/.env` holds `APP_TOTP_KEY`,
which no backup contains: restoring with another key disables everyone's
two-factor sign-in. Delete `backups/borg-key.txt` once it's stored.

Each backup is pruned to the last 30 days (`BORG_KEEP_WITHIN` in
`prod/sitnisctl.conf`), so deleted accounts also disappear from backups.
See [Personal data and retention](#personal-data-and-retention).

**BorgBase.** Create a repository there, and add root's SSH public key to
it (`sudo ssh-keygen -t ed25519 -f /root/.ssh/borgbase`, then upload the
`.pub`). Give its append-only access if you can, so a compromised server
can't delete its backups. Then:

```sh
sudo cp prod/sitnisctl.conf.example prod/sitnisctl.conf
# in prod/sitnisctl.conf: BORG_RSH="ssh -i /root/.ssh/borgbase -o BatchMode=yes"
sudo prod/sitnisctl borg-init --borgbase ssh://xxxxxxxx@xxxxxxxx.repo.borgbase.com/./repo
```

It creates the repository there with the same passphrase. From then on,
each backup goes to both. With append-only access, pruning there only
marks archives deleted. Compact the repository from BorgBase's side as
its docs describe.

**Restoring** stops the app, recreates the database from the backup,
replaces the stored files, applies any newer release's database changes,
and starts the app:

```sh
sudo prod/sitnisctl backups
sudo prod/sitnisctl restore daily-2026-12-24T03-30-00
sudo prod/sitnisctl restore --borgbase daily-2026-12-24T03-30-00   # from BorgBase
```

On a new server, run `install` with the old `prod/.env`, and copy
`prod/borg-passphrase` and `prod/sitnisctl.conf` back. Then `restore`. For
the local repository, get `backups/borg` back from BorgBase with `borg`,
or restore with `--borgbase`. After restoring an older backup, users who
deleted their account since are back: delete them again, and tell them.

**Watching them.** After each backup `sitnisctl` writes a report into
the `backups` volume: for each repository, whether the backup worked,
its archives, and the newest one's sizes, from `borg list` and `borg
info`. The report has no passphrase, key or BorgBase address, and the
app can't open the repositories. Administrators see it in
**Administracija → Rezervne kopije**, and **Pregled** says when a backup
failed, a repository can't be read, or the newest backup is more than 36
hours old. `sudo prod/sitnisctl backup-report` rewrites the report
without making a backup, e.g. right after upgrading to a release that
brings it.

### Backups by hand

```sh
cd /usr/local/docker/sitnis
# Database, as SQL.
sudo docker compose -f prod/docker-compose.yml exec -T db \
  pg_dump -U sitnis -d sitnis | gzip > sitnis-$(date +%F).sql.gz
# Profile photos and monthly reports.
sudo docker run --rm -v sitnis_storage:/data:ro -v "$PWD":/backup debian:trixie-slim \
  tar czf /backup/storage-$(date +%F).tar.gz -C /data .
```

Restoring them onto a running deployment:

```sh
sudo docker compose -f prod/docker-compose.yml stop sitnis
sudo docker compose -f prod/docker-compose.yml exec -T db psql -U sitnis -d postgres \
  -c 'DROP DATABASE sitnis WITH (FORCE)' -c 'CREATE DATABASE sitnis OWNER sitnis'
gunzip -c sitnis-YYYY-MM-DD.sql.gz |
  sudo docker compose -f prod/docker-compose.yml exec -T db psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 -q
sudo docker run --rm -v sitnis_storage:/data -v "$PWD":/backup debian:trixie-slim \
  tar xzf /backup/storage-YYYY-MM-DD.tar.gz -C /data
sudo docker compose -f prod/docker-compose.yml run --rm sitnis /bin/sitnis migrate
sudo docker compose -f prod/docker-compose.yml start sitnis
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
  `APP_OPERATOR_COUNTRY` in `prod/.env` (see [Configure](#2-configure)),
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
  files: `sitnisctl upgrade` (or `docker compose -f
  prod/docker-compose.yml up -d` after getting them) recreates the
  containers with it, which also deletes their old, unlimited logs. If you keep your own
  Compose file, add the block to each service. NGINX's own access log
  holds IP addresses too; Debian's logrotate keeps it for 14 days. The
  app's own copies for the admin page (`APP_LOG_DIR`, the `logs` volume:
  the log and the audit log) are limited the same way and also deleted
  after 14 days.
- **Administrators see accounts, not expenses.** Whom you make an
  administrator (`sitnis admin grant`) sees users' names and addresses,
  their sign-in activity and how many expenses their household has, the
  log, and the audit log (who signed in or changed what about their
  account, and from which IP address); the privacy page says so.
- **Keep backups for a limited time,** at most 30 days, so that deleted
  accounts disappear from them too. `sitnisctl backup` prunes its borg
  repositories to 30 days (`BORG_KEEP_WITHIN`). With backups made by hand,
  delete old ones after each backup, for example:

  ```sh
  find /usr/local/docker/sitnis -maxdepth 1 -name 'sitnis-*.sql.gz' -mtime +30 -delete
  find /usr/local/docker/sitnis -maxdepth 1 -name 'storage-*.tar.gz' -mtime +30 -delete
  ```

  After restoring an older backup, users who deleted their account since
  are back: delete them again (and tell them).
- **What the app deletes itself:** expired sessions, sent mail (and mail
  it gave up on) after 30 days, used or expired one-time links after 7 days, and downloadable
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
  docker compose -f prod/docker-compose.yml exec sitnis /bin/sitnis storage check
  docker compose -f prod/docker-compose.yml exec sitnis /bin/sitnis storage check -delete
  ```

  Files changed in the last hour are skipped (`-min-age`), since a file is
  stored just before the row that refers to it.

## Troubleshooting

- **Compose won't start:** it names any secret missing from
  `prod/.env`.
- **The app's container isn't healthy:** check
  `docker compose -f prod/docker-compose.yml logs sitnis` for the
  startup error.
- **Sign-in works but the camera doesn't:** the site must be on HTTPS.
- **Every request appears to come from 172.x.x.x:** NGINX isn't sending
  `X-Real-IP`, or `APP_TRUSTED_PROXIES` doesn't include Docker's network.
- **Amounts in other currencies aren't converted:** the exchange rates
  haven't been fetched yet. The logs show when NBS can't be reached; failed
  fetches are retried every 30 minutes until noon.
- **Building the image yourself:** run `task build-image` from a checkout;
  it builds `dusnm1/sitnis:latest` for the local machine.
