-- Upgrade an existing database to 1.0.0: personal data exports, account
-- deletion, and choosing which notifications reach the inbox. Run it once,
-- before starting the 1.0.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.0.0.sql
--
-- It upgrades 0.0.20 or 0.0.21 (the same schema). Coming from 0.0.19 or
-- older, run the earlier scripts first.

BEGIN;

-- Copies of a user's personal data, compiled in the background.
CREATE TABLE data_exports (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    status        text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready', 'failed')),
    storage_key   text CHECK (storage_key <> ''),
    size          bigint CHECK (size > 0),
    requested_at  timestamptz NOT NULL DEFAULT now(),
    ready_at      timestamptz,
    expires_at    timestamptz,
    error         text,
    CHECK (status <> 'ready' OR (storage_key IS NOT NULL AND size IS NOT NULL AND ready_at IS NOT NULL AND expires_at IS NOT NULL))
);
CREATE INDEX data_exports_user_idx ON data_exports (user_id, requested_at DESC);
CREATE UNIQUE INDEX data_exports_pending_key ON data_exports (user_id) WHERE status = 'pending';

-- "Your data is ready" in the inbox.
ALTER TABLE notifications
    ADD COLUMN export_id uuid REFERENCES data_exports (id) ON DELETE CASCADE,
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('monthly_report', 'expense_assigned', 'data_export')),
    ADD CONSTRAINT notifications_check2 CHECK (kind <> 'data_export' OR export_id IS NOT NULL);

-- Which notifications reach the inbox (and devices); off until turned on.
ALTER TABLE users
    ADD COLUMN app_reports boolean NOT NULL DEFAULT false,
    ADD COLUMN app_expenses boolean NOT NULL DEFAULT false;

-- Households nobody is in any more (left behind by earlier versions)
-- hold nothing anyone can see; remove them with their categories.
DELETE FROM households h
WHERE NOT EXISTS (SELECT 1 FROM household_members m WHERE m.household_id = h.id);

COMMIT;
