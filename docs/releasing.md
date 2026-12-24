# Releasing Sitniš

A server release is a `vX.Y.Z` tag on `main`. Pushing it runs
[`release.yml`](../.github/workflows/release.yml):
1. The checks of `ci.yml`.
2. A check that the tag, the changelog's newest release and
   `SITNIS_VERSION` in `docker/prod/.env.example` agree.
3. The image `dusnm1/sitnis:X.Y.Z` and `:latest` for linux/amd64 and
   linux/arm64.
4. The GitHub release.

Then [`deploy.yml`](../.github/workflows/deploy.yml) upgrades the
production server once you approve it. [`website.yml`](../.github/workflows/website.yml)
publishes sitnis.rs, whose install guide now names the release. Desktop releases (`desktop-vX.Y.Z`)
are separate; see [desktop.md](desktop.md).

## Steps

1. **Database changes**: when a release changes the schema, change
   `docker/provision/01-schema.sql` (fresh databases). Add
   `docs/upgrade/X.Y.Z.sql` (existing ones) and its version to the
   `schema_migrations` list at the end of `01-schema.sql`.
   - The script is one transaction, between a `BEGIN;` line and a
     `COMMIT;` line. `sitnis migrate` runs it in a transaction of its own
     that also records it.
   - Tables that clients sync also need the PowerSync grant and
     publication, guarded as in `docs/upgrade/1.2.0.sql`.
   - CI checks that a database upgraded from the previous release matches
     a fresh one (`.github/scripts/schema-check.sh`). Run it locally with
     `go-task envup` and
     `.github/scripts/schema-check.sh postgres://sitnis:sitnis@localhost:5432/sitnis`.
2. **What's new**: add the release at the top of `ui/src/lib/changelog.ts`.
   Optionally write the GitHub release's notes in English in
   `docs/releases/X.Y.Z.md`. Without it, the notes are the changelog's
   highlights. An "Upgrading" section is added either way.
3. **The release commit and tag**, on a clean `main`, with only the
   changelog (and notes) uncommitted:

   ```sh
   task release:prepare -- X.Y.Z
   git show                      # check it
   git push origin main vX.Y.Z   # publishes the release
   ```

   It points `docker/prod/.env.example`, the compose file's comment,
   `docs/deployment.md` and both website install pages at the release. It
   commits, signed off, and tags.
4. **Watch** the `release` run in Actions. When it finishes, approve the
   `deploy` run to upgrade the server. The `website` run publishes the
   site by itself.

If the image push fails, re-run the job. As a last resort, `task
release-image` at the tag builds and pushes it from your machine.

## One-time setup

### Docker Hub

1. Create a Docker Hub personal access token with **Read & Write**
   access: Account settings → Personal access tokens. A personal token
   can't be limited to one repository; it can push to every repository
   of the account, so make one for this workflow alone, with an
   expiry date, and revoke it if it leaks. (Only an organization access
   token can be limited to chosen repositories.)
2. In GitHub, add the repository secrets `DOCKERHUB_USERNAME` (`dusnm1`)
   and `DOCKERHUB_TOKEN`: Settings → Secrets and variables → Actions.

`release.yml` uses them only in its image job. The GitHub release uses the
workflow's own `GITHUB_TOKEN`.

## Deploying

`deploy.yml` connects to the server over SSH with a key that can run only
`sitnisctl ci-deploy VERSION`. That upgrades the server like
`sitnisctl upgrade`: backup, migration, health check, and rollback on
failure. Its output is the job's log. Nothing else on the server is
reachable with the key, and the server's own secrets (`prod/.env`, the
borg passphrase) never leave it. The repository is public and `main` has
no branch protection, so every run waits for your approval in the
`production` environment.

On the server, once:

```sh
# A user for the deploy key, and one sudo rule: sitnisctl ci-deploy.
sudo useradd --create-home --shell /bin/sh sitnis-deploy
echo 'sitnis-deploy ALL=(root) NOPASSWD: /usr/local/docker/sitnis/prod/sitnisctl ci-deploy *' |
  sudo tee /etc/sudoers.d/sitnis-deploy && sudo chmod 440 /etc/sudoers.d/sitnis-deploy
sudo visudo -c

# The key, made for this alone. Its private half goes to GitHub.
ssh-keygen -t ed25519 -N '' -C sitnis-deploy -f sitnis-deploy
sudo install -d -m 700 -o sitnis-deploy -g sitnis-deploy ~sitnis-deploy/.ssh
printf 'restrict,command="sudo -n /usr/local/docker/sitnis/prod/sitnisctl ci-deploy \\"$SSH_ORIGINAL_COMMAND\\"" %s\n' "$(cat sitnis-deploy.pub)" |
  sudo tee ~sitnis-deploy/.ssh/authorized_keys
sudo chown sitnis-deploy: ~sitnis-deploy/.ssh/authorized_keys && sudo chmod 600 ~sitnis-deploy/.ssh/authorized_keys
```

`restrict` turns off forwarding, a terminal and everything else.
`command=` runs `ci-deploy` whatever the client sends, and `ci-deploy`
accepts only a version (`X.Y.Z`). `prod/sitnisctl` and its directory must
stay owned by root and writable only by root, since the rule runs it as
root.

In GitHub:
1. Settings → Environments → **New environment** `production`.
   - Add yourself under **Required reviewers**.
   - Under **Deployment branches and tags**, allow only `main`. Deploys
     after a release run from `main`, as `workflow_run` does, and so do
     manual runs.
2. Add the environment secrets:
   - `DEPLOY_HOST`: the server's address.
   - `DEPLOY_USER`: `sitnis-deploy`.
   - `DEPLOY_SSH_KEY`: the contents of `sitnis-deploy`, the private key.
     Then delete the file.
   - `DEPLOY_KNOWN_HOSTS`: the server's host key line. Take it from
     `ssh-keyscan -t ed25519 your.server` and compare its fingerprint with
     `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` on the server.
   - `DEPLOY_PORT`, if not 22.
3. Add the repository **variable** (not secret) `DEPLOY_ENABLED` = `true`,
   and optionally `DEPLOY_URL` (the site, shown on the run). Without it,
   `deploy.yml` skips itself, so forks never try to deploy.

To deploy a release by hand (again, or an older one): Actions → deploy →
**Run workflow** with its version. To turn deploys off, set
`DEPLOY_ENABLED` to `false`, or remove the key line from
`authorized_keys`.

The first upgrade to a release with `sitnisctl` (1.8.0) is done on the
server by hand, as in [deployment.md](deployment.md#upgrading). Install
the key after that.

## Website

[`website.yml`](../.github/workflows/website.yml) publishes `website/`
from `main` to the web server with rsync over SSH:
- after each server release;
- after a push to `main` that changes `website/`;
- after `task desktop:release`;
- by hand with `gh workflow run website.yml`.

Before publishing, `.github/scripts/website-check.sh` checks that every
release the pages link to is out: the server release in the install guide,
and each desktop download file. When one isn't, a push waits (the run
says so), and a release or manual run fails, naming what's missing.

The key can do nothing but write into the site's folder. Its
`authorized_keys` line runs `rrsync`, which comes with rsync (Debian's
`rsync` package installs it as `/usr/bin/rrsync`). On the web server,
once:

```sh
# A user that owns the site's folder, and nothing else.
sudo useradd --create-home --shell /bin/sh sitnis-web
sudo chown -R sitnis-web: /var/www/sitnis.rs

ssh-keygen -t ed25519 -N '' -C sitnis-web -f sitnis-web
sudo install -d -m 700 -o sitnis-web -g sitnis-web ~sitnis-web/.ssh
printf 'restrict,command="/usr/bin/rrsync /var/www/sitnis.rs" %s\n' "$(cat sitnis-web.pub)" |
  sudo tee ~sitnis-web/.ssh/authorized_keys
sudo chown sitnis-web: ~sitnis-web/.ssh/authorized_keys && sudo chmod 600 ~sitnis-web/.ssh/authorized_keys
```

In GitHub:
1. Settings → Environments → **New environment** `website`, with
   deployments allowed only from `main`. A required reviewer is optional
   here: the site is public pages, reviewed when they're committed.
2. Add the environment secrets:
   - `WEBSITE_HOST`;
   - `WEBSITE_USER` (`sitnis-web`);
   - `WEBSITE_SSH_KEY`: the contents of `sitnis-web`, then delete the
     file;
   - `WEBSITE_KNOWN_HOSTS`: the host key line, checked as for deploying;
   - `WEBSITE_PORT`, if not 22.
3. Add the repository variables `WEBSITE_ENABLED` = `true` and
   `WEBSITE_URL` = `https://sitnis.rs`. After publishing, the run checks
   that the site serves the new home page.

On the same server as the app, `WEBSITE_HOST` and `WEBSITE_KNOWN_HOSTS`
are the same as `DEPLOY_HOST` and `DEPLOY_KNOWN_HOSTS`, but keep the two
users and keys apart.
