-- Upgrade an existing database to 0.0.5: monthly reports, the inbox and
-- web push. Run it once, before starting the 0.0.5 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/0.0.5.sql
--
-- It only adds a column and tables, so existing data is untouched. New
-- installs get all of it from docker/provision/01-schema.sql.

BEGIN;

-- Whose expenses the monthly report covers: the whole household's, or
-- only the user's own.
ALTER TABLE users ADD COLUMN report_scope text NOT NULL DEFAULT 'household'
    CHECK (report_scope IN ('household', 'own'));

-- Monthly reports: a PDF of the month's expenses, made for each user on
-- the 1st of the next month and kept in file storage under storage_key.
-- One per user and month, so the job can run again (after downtime)
-- without making two. Server-only.
CREATE TABLE monthly_reports (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- The household the report was made for (the user's at the time).
    household_id  uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    -- The month's first day.
    month         date NOT NULL CHECK (extract(day FROM month) = 1),
    -- users.report_scope when it was made.
    scope         text NOT NULL CHECK (scope IN ('household', 'own')),
    storage_key   text NOT NULL CHECK (storage_key <> ''),
    size          integer NOT NULL CHECK (size > 0),
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, month)
);

-- A user's inbox. A notification is a kind and what it is about, not
-- text: clients word it. read_at is NULL until the user has seen it.
-- Server-only.
CREATE TABLE notifications (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind        text NOT NULL CHECK (kind IN ('monthly_report')),
    report_id   uuid REFERENCES monthly_reports (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    read_at     timestamptz,
    CHECK (kind <> 'monthly_report' OR report_id IS NOT NULL)
);
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC);

-- Web Push subscriptions (RFC 8030), one per signed-in browser that turned
-- notifications on. They end with the session: signing out of a device
-- stops its notifications. Server-only.
CREATE TABLE push_subscriptions (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    session_id  uuid NOT NULL REFERENCES sessions (id) ON DELETE CASCADE,
    -- The push service URL, and the browser's P-256 public key and auth
    -- secret (base64url) the payload is encrypted with (RFC 8291).
    endpoint    text NOT NULL UNIQUE CHECK (endpoint LIKE 'https://%'),
    p256dh      text NOT NULL,
    auth        text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX push_subscriptions_user_idx ON push_subscriptions (user_id);
CREATE INDEX push_subscriptions_session_idx ON push_subscriptions (session_id);

COMMIT;
