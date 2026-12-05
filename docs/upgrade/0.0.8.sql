-- Upgrade an existing database to 0.0.8: the secondary currency. Run it
-- once, before starting the 0.0.8 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/0.0.8.sql
--
-- It only adds a column (NULL for everyone: no secondary currency).
-- Coming from 0.0.4 or older, run 0.0.5.sql first.

BEGIN;

-- A second currency the app can switch every amount to (the header's
-- switch), e.g. EUR for a user who shows dinars; NULL for none. Never the
-- same as currency: setting currency to it clears it.
ALTER TABLE users ADD COLUMN secondary_currency char(3)
    CHECK (secondary_currency ~ '^[A-Z]{3}$' AND secondary_currency <> currency);

COMMIT;
