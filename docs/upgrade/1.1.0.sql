-- Upgrade an existing database to 1.1.0: splitting a bill among household
-- members, and telling users when the app is updated. Run it once,
-- before starting the 1.1.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.1.0.sql
--
-- It upgrades 1.0.0. Coming from an older version, run the earlier scripts
-- first.

BEGIN;

-- How a bill is split, for reopening the split the way it was made.
ALTER TABLE expenses
    ADD COLUMN split_mode text CHECK (split_mode IN ('equal', 'percent', 'amounts'));

-- Each member's part of a split bill; see docker/provision/01-schema.sql.
CREATE TABLE expense_splits (
    expense_id    uuid NOT NULL,
    household_id  uuid NOT NULL,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    weight        bigint NOT NULL CHECK (weight > 0),
    amount        bigint NOT NULL CHECK (amount >= 0),
    PRIMARY KEY (expense_id, user_id),
    FOREIGN KEY (expense_id, household_id) REFERENCES expenses (id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE,
    FOREIGN KEY (user_id, household_id) REFERENCES household_members (user_id, household_id)
        DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX expense_splits_user_idx ON expense_splits (user_id);

-- A member split a bill with the user; the app was updated to a release.
ALTER TABLE notifications
    ADD COLUMN app_version text,
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check
        CHECK (kind IN ('monthly_report', 'expense_assigned', 'data_export', 'expense_split', 'app_updated')),
    ADD CONSTRAINT notifications_check3 CHECK (kind <> 'expense_split' OR expense_id IS NOT NULL),
    ADD CONSTRAINT notifications_check4 CHECK (kind <> 'app_updated' OR app_version IS NOT NULL);

-- The last release announced to the users. This database ran 1.0.0, so
-- starting 1.1.0 announces it.
CREATE TABLE app_state (
    id                boolean PRIMARY KEY DEFAULT true CHECK (id),
    announced_version text NOT NULL
);
INSERT INTO app_state (announced_version) VALUES ('1.0.0');

-- PowerSync syncs expenses; its role and publication get the splits too.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'powersync_role') THEN
        GRANT SELECT ON expense_splits TO powersync_role;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_publication WHERE pubname = 'powersync') THEN
        ALTER PUBLICATION powersync ADD TABLE expense_splits;
    END IF;
END
$$;

COMMIT;
