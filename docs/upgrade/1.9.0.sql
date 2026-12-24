-- Upgrade an existing database to 1.9.0: administrators, who see the
-- instance's health, accounts, invites, mail delivery, background jobs
-- and log on the Administracija page (never a household's expenses).
-- Only `sitnis admin grant <email>` on the server makes one.
--
-- `sitnis migrate` (and `sitnisctl upgrade`) runs it for you. To run it by
-- hand instead, once, before starting the 1.9.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.9.0.sql
--
-- It upgrades 1.8.x. Coming from an older version, run the earlier scripts
-- first.

BEGIN;

-- See docker/provision/01-schema.sql.
ALTER TABLE users ADD COLUMN is_admin boolean NOT NULL DEFAULT false;

COMMIT;
