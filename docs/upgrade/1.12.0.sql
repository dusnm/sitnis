-- Upgrade an existing database to 1.12.0: the part of a bill that people
-- outside the household had and paid back, which isn't the household's
-- spending (a bar tab with friends), and splitting a bill among members
-- by its items.
--
-- `sitnis migrate` (and `sitnisctl upgrade`) runs it for you. To run it by
-- hand instead, once, before starting the 1.12.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.12.0.sql
--
-- It upgrades 1.11.x. Coming from an older version, run the earlier scripts
-- first.

BEGIN;

-- See docker/provision/01-schema.sql.
ALTER TABLE expenses ADD COLUMN outside bigint NOT NULL DEFAULT 0
    CHECK (outside = 0 OR (outside > 0 AND outside < total));

ALTER TABLE expense_items
    ADD COLUMN outside_quantity numeric(12, 3) NOT NULL DEFAULT 0
        CHECK (outside_quantity >= 0 AND outside_quantity <= quantity),
    ADD COLUMN outside_total bigint NOT NULL DEFAULT 0
        CHECK (outside_total BETWEEN least(0, total) AND greatest(0, total));

ALTER TABLE expenses DROP CONSTRAINT expenses_split_mode_check,
    ADD CONSTRAINT expenses_split_mode_check
        CHECK (split_mode IN ('equal', 'percent', 'amounts', 'items'));

-- A bill split by items (split_mode 'items'): who had each line of the
-- household's part (total - outside_total). weight is 1 for a line one
-- member had, 1 each for one shared equally, and the member's pieces in
-- thousandths for one divided by pieces; amount is their part of the
-- line, spread by largest remainder and recomputed with it. Like
-- expense_splits, the owner's part of a line is what the others' leave,
-- so a member who leaves hands their lines back; each member's
-- expense_splits amount is the sum of their lines.
CREATE TABLE expense_item_splits (
    item_id       uuid NOT NULL REFERENCES expense_items (id) ON DELETE CASCADE,
    expense_id    uuid NOT NULL,
    household_id  uuid NOT NULL,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    weight        bigint NOT NULL CHECK (weight > 0),
    amount        bigint NOT NULL,
    PRIMARY KEY (item_id, user_id),
    FOREIGN KEY (expense_id, household_id) REFERENCES expenses (id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE,
    FOREIGN KEY (user_id, household_id) REFERENCES household_members (user_id, household_id)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX expense_item_splits_expense_idx ON expense_item_splits (expense_id);
CREATE INDEX expense_item_splits_user_idx ON expense_item_splits (user_id);

COMMIT;
