-- Upgrade an existing database to 1.3.0: themes (the palette behind the
-- accent color) and an icons-only main menu, chosen per device. Run it once, before starting the 1.3.0
-- image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.3.0.sql
--
-- It upgrades 1.2.x. Coming from an older version, run the earlier scripts
-- first.

BEGIN;

ALTER TABLE user_settings
    ADD COLUMN theme text NOT NULL DEFAULT 'sitnis'
        CHECK (theme IN ('sitnis', 'racun', 'grafit', 'ponoc', 'kontrast')),
    ADD COLUMN menu_icons boolean NOT NULL DEFAULT false;

COMMIT;
