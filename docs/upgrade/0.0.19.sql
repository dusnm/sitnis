-- Upgrade an existing database to 0.0.19: email (verification, password
-- reset, address change, notification emails). Run it once, before
-- starting the 0.0.19 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/0.0.19.sql
--
-- Existing accounts are marked verified, so turning email on doesn't ask
-- them to confirm their addresses. Coming from 0.0.16 or older, run the
-- earlier scripts first.

BEGIN;

ALTER TABLE users
    ADD COLUMN email_verified_at timestamptz,
    ADD COLUMN email_reports   boolean NOT NULL DEFAULT false,
    ADD COLUMN email_security  boolean NOT NULL DEFAULT false,
    ADD COLUMN email_household boolean NOT NULL DEFAULT false,
    ADD COLUMN email_unsubscribe_token text UNIQUE CHECK (email_unsubscribe_token <> '');

UPDATE users SET email_verified_at = now();

CREATE TABLE email_tokens (
    id          uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose     text NOT NULL CHECK (purpose IN ('verify', 'reset', 'change')),
    token_hash  bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    email       text NOT NULL CHECK (email <> ''),
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz
);
CREATE INDEX email_tokens_user_idx ON email_tokens (user_id, purpose);

CREATE TABLE email_outbox (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    user_id          uuid REFERENCES users (id) ON DELETE CASCADE,
    kind             text NOT NULL CHECK (kind <> ''),
    to_address       text NOT NULL CHECK (to_address <> ''),
    subject          text NOT NULL,
    text_body        text,
    html_body        text,
    unsubscribe_url  text,
    attachment_key   text CHECK (attachment_key <> ''),
    attachment_name  text,
    token_id         uuid REFERENCES email_tokens (id) ON DELETE SET NULL,
    attempts         smallint NOT NULL DEFAULT 0,
    next_attempt_at  timestamptz NOT NULL DEFAULT now(),
    sent_at          timestamptz,
    failed_at        timestamptz,
    last_error       text,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (attachment_key IS NULL OR attachment_name IS NOT NULL)
);
CREATE INDEX email_outbox_due_idx ON email_outbox (next_attempt_at) WHERE sent_at IS NULL AND failed_at IS NULL;

COMMIT;
