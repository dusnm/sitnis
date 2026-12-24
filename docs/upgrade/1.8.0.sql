-- Upgrade an existing database to 1.8.0: schema_migrations, which records
-- the upgrade scripts a database has had, so `sitnis migrate` (and
-- `sitnisctl upgrade`) applies each release's script once, in order. The
-- server won't start while a script built into it is missing.
--
-- `sitnis migrate` runs it for you: on a database without the table it
-- first records the scripts up to the release the server last ran. To run
-- it by hand instead, once, before starting the 1.8.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.8.0.sql
--
-- It upgrades 1.7.x. Coming from an older version, run the earlier scripts
-- first: it records them all as applied.

BEGIN;

-- See docker/provision/01-schema.sql.
CREATE TABLE IF NOT EXISTS schema_migrations (
    version    text PRIMARY KEY,
    applied_at timestamptz NOT NULL DEFAULT now()
);

INSERT INTO schema_migrations (version) VALUES
    ('0.0.5'),
    ('0.0.8'),
    ('0.0.12'),
    ('0.0.17'),
    ('0.0.19'),
    ('0.0.20'),
    ('1.0.0'),
    ('1.1.0'),
    ('1.2.0'),
    ('1.3.0'),
    ('1.5.0'),
    ('1.6.0'),
    ('1.7.0'),
    ('1.8.0')
    ON CONFLICT (version) DO NOTHING;

COMMIT;
