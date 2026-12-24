-- Upgrade an existing database to 1.7.0: a household's budget (budžet),
-- one amount for a month from a chosen day, optionally split by category
-- group. Run it once, before starting the 1.7.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.7.0.sql
--
-- It upgrades 1.6.x. Coming from an older version, run the earlier scripts
-- first.

BEGIN;

-- Budgets; see docker/provision/01-schema.sql.
-- A household's budget: how much it means to spend in a month that starts
-- on start_day (1-28; e.g. the 15th, for a payday), against the
-- household's spending as Statistika counts it, in currency. Any member
-- can change it.
CREATE TABLE budgets (
    household_id uuid PRIMARY KEY REFERENCES households (id) ON DELETE CASCADE,
    -- In minor units of currency.
    amount       bigint NOT NULL CHECK (amount > 0),
    currency     char(3) NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    start_day    smallint NOT NULL DEFAULT 1 CHECK (start_day BETWEEN 1 AND 28),
    -- Whether it is split by category group (budget_groups); the split is
    -- kept while it isn't.
    advanced     boolean NOT NULL DEFAULT false,
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- A budget's split by category group: each group's share in basis points
-- (10000 is all of it), so a new total keeps the split. Shares of groups
-- since deleted go to the rest in proportion; a new group starts at 0.
CREATE TABLE budget_groups (
    household_id uuid NOT NULL REFERENCES budgets (household_id) ON DELETE CASCADE,
    group_id     uuid NOT NULL,
    share        integer NOT NULL CHECK (share BETWEEN 0 AND 10000),
    -- A locked share stays put while the others are moved.
    locked       boolean NOT NULL DEFAULT false,
    PRIMARY KEY (household_id, group_id),
    FOREIGN KEY (group_id, household_id) REFERENCES category_groups (id, household_id)
        ON DELETE CASCADE
);

COMMIT;
