-- Upgrade an existing database to 1.6.0: a phone's bottom bar, chosen per
-- device, and receipts' printed text (the journal), for printing a copy.
-- Run it once, before starting the 1.6.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.6.0.sql
--
-- It upgrades 1.5.x. Coming from an older version, run the earlier scripts
-- first.
--
-- Receipts imported before 1.6.0 have no journal yet. Once the server
-- starts, its receipt jobs fetch each one's from the Tax Administration
-- portal in the background, a few at a time, items left as they are.

BEGIN;

ALTER TABLE user_settings
    ADD COLUMN phone_tabs text[] NOT NULL DEFAULT '{home,expenses,search,inbox}'
        CHECK (cardinality(phone_tabs) = 4 AND phone_tabs <@
               '{home,expenses,search,inbox,stats,obligations,household,files,settings}'::text[]);

ALTER TABLE expenses ADD COLUMN journal text;

COMMIT;
