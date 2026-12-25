-- Upgrade an existing database to 1.10.0: bookmarks on expenses, each
-- member's own, to find important expenses again; and the logos of the
-- shops on the price lists.
--
-- `sitnis migrate` (and `sitnisctl upgrade`) runs it for you. To run it by
-- hand instead, once, before starting the 1.10.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.10.0.sql
--
-- It upgrades 1.9.x. Coming from an older version, run the earlier scripts
-- first.

BEGIN;

-- See docker/provision/01-schema.sql.
-- A member's bookmark on one of their household's expenses, to find it
-- again (a warranty, a bill for taxes). Each member's are their own.
-- Like expense_splits, only members of the expense's household; a move
-- between households drops the ones that would cross it (see
-- households.move).
CREATE TABLE expense_bookmarks (
    expense_id    uuid NOT NULL,
    household_id  uuid NOT NULL,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at    timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (expense_id, user_id),
    FOREIGN KEY (expense_id, household_id) REFERENCES expenses (id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE,
    FOREIGN KEY (user_id, household_id) REFERENCES household_members (user_id, household_id)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX expense_bookmarks_user_idx ON expense_bookmarks (user_id, created_at DESC);

-- See docker/provision/01-schema.sql.
-- The logos of the shops whose price lists are on data.gov.rs, one per
-- catalog organization (pkg/services/shoplogos). The refresh records
-- the organizations it sees (pending); the worker looks each up for its
-- business number and website, fetches its logo (or the website's icon)
-- and stores it redrawn as a 128 px PNG under file_key, which shows
-- from then on. version counts the stored files, for clients' caches.
-- Not personal data. Server-only.
CREATE TABLE shop_logos (
    org_id      text PRIMARY KEY,
    name        text NOT NULL,
    -- The catalog's logo addresses, as last seen; a change fetches again.
    logo_url    text,
    thumb_url   text,
    -- From the organization: its PIB (9 digits) or registration number
    -- (MB, 8 digits), whichever it gave, and its website.
    tax_id      text CHECK (tax_id ~ '^[0-9]{9}$'),
    mb          text CHECK (mb ~ '^[0-9]{8}$'),
    website     text,
    file_key    text,
    version     integer NOT NULL DEFAULT 0,
    status      text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready', 'failed')),
    checked_at  timestamptz,
    -- A logo being fetched again keeps showing the file it has.
    CHECK (status <> 'ready' OR file_key IS NOT NULL)
);
CREATE INDEX shop_logos_mb_idx ON shop_logos (mb) WHERE mb IS NOT NULL;

-- Which logo a receipt seller (PIB) shows: by the organization's PIB, or
-- through the seller's match to a registered company (shop_activities)
-- when the organization gave its MB. Kept when shop_activities is
-- cleared, so old receipts keep their logo. Server-only.
CREATE TABLE shop_logo_sellers (
    tax_id  text PRIMARY KEY,
    org_id  text NOT NULL REFERENCES shop_logos (org_id) ON DELETE CASCADE
);

COMMIT;
