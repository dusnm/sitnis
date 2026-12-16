-- Upgrade an existing database to 1.5.0: subscriptions (pretplate),
-- recurring payments that become an expense every week, month, few months
-- or year until they are cancelled, listed under Obaveze; and Pretplate,
-- a new built-in category their charges go in; and exchange_rate_days,
-- the days whose NBS list in effect is known, as spending now converts at
-- the list of its own day. Run it once, before starting the 1.5.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.5.0.sql
--
-- It upgrades 1.4.x. Coming from an older version, run the earlier scripts
-- first.

BEGIN;

-- Subscriptions; see docker/provision/01-schema.sql.
CREATE TABLE subscriptions (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    household_id    uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    owner_id        uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    added_by        uuid REFERENCES users (id) ON DELETE SET NULL,
    name            text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 100),
    amount          bigint NOT NULL CHECK (amount > 0),
    currency        char(3) NOT NULL DEFAULT 'RSD' CHECK (currency ~ '^[A-Z]{3}$'),
    period          text NOT NULL CHECK (period IN ('weekly', 'monthly', 'months', 'yearly')),
    months          smallint CHECK (months BETWEEN 2 AND 24),
    anchor_on       date NOT NULL,
    next_due_on     date NOT NULL,
    cancelled_at    timestamptz,
    website         text CHECK (website ~ '^https?://' AND length(website) <= 2048),
    icon_key        text,
    icon_status     text CHECK (icon_status IN ('pending', 'ready', 'failed')),
    icon_fetched_at timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    CHECK ((period = 'months') = (months IS NOT NULL)),
    CHECK ((website IS NULL) = (icon_status IS NULL)),
    CHECK (icon_key IS NULL OR icon_status = 'ready'),
    -- Target for expenses' same-household foreign key.
    UNIQUE (id, household_id),
    -- The owner is a member of the household; checked at the end of the
    -- transaction, so a household move can update both.
    FOREIGN KEY (owner_id, household_id) REFERENCES household_members (user_id, household_id)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX subscriptions_household_idx ON subscriptions (household_id);
CREATE INDEX subscriptions_owner_idx ON subscriptions (owner_id);
CREATE INDEX subscriptions_due_idx ON subscriptions (next_due_on) WHERE cancelled_at IS NULL;
CREATE INDEX subscriptions_icon_pending_idx ON subscriptions (id) WHERE icon_status = 'pending';

-- A charge's expense names its subscription and the date it fell due.
ALTER TABLE expenses
    ADD COLUMN subscription_id uuid REFERENCES subscriptions (id) ON DELETE SET NULL,
    ADD COLUMN subscription_due_on date,
    ADD UNIQUE (subscription_id, subscription_due_on);

-- Pretplate, taxonomy code 39, in Obrazovanje i slobodno vreme (group 9),
-- or Ostalo (13) where a household deleted that group. A household that
-- already made its own "Pretplate" gets that category coded instead.
ALTER TABLE categories
    DROP CONSTRAINT categories_code_check,
    ADD CONSTRAINT categories_code_check CHECK (code BETWEEN 1 AND 39);
ALTER TABLE price_list_products
    DROP CONSTRAINT price_list_products_code_check,
    ADD CONSTRAINT price_list_products_code_check CHECK (code BETWEEN 1 AND 39);

UPDATE categories SET code = 39
WHERE name = 'Pretplate' AND code IS NULL;

INSERT INTO categories (household_id, name, code, group_id)
SELECT h.id, 'Pretplate', 39, (
    SELECT g.id FROM category_groups g
    WHERE g.household_id = h.id AND g.code IN (9, 13)
    ORDER BY g.code
    LIMIT 1)
FROM households h
WHERE NOT EXISTS (SELECT 1 FROM categories c WHERE c.household_id = h.id AND (c.code = 39 OR c.name = 'Pretplate'));

-- The days whose NBS list in effect is known; see
-- docker/provision/01-schema.sql. The server fills in the lists of past
-- days with spending on its own (a backfill) once started.
CREATE TABLE exchange_rate_days (
    day        date PRIMARY KEY,
    list_date  date NOT NULL REFERENCES exchange_rate_lists (list_date) ON DELETE CASCADE
);

COMMIT;
