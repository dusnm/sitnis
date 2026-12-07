-- Upgrade an existing database to 0.0.17: receipts without items can be
-- put in a category group. Run it once, before starting the 0.0.17 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/0.0.17.sql
--
-- Existing expenses keep no group. Coming from 0.0.11 or older, run
-- 0.0.12.sql first.

BEGIN;

ALTER TABLE expenses
    ADD COLUMN category_group_id uuid,
    ADD FOREIGN KEY (category_group_id, household_id) REFERENCES category_groups (id, household_id)
        DEFERRABLE INITIALLY DEFERRED;

CREATE INDEX expenses_category_group_idx ON expenses (category_group_id) WHERE category_group_id IS NOT NULL;

COMMIT;
