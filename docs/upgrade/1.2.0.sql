-- Upgrade an existing database to 1.2.0: paying an expense in
-- installments (card installments, post-dated cheques, deferred payment),
-- cheque reminders, and how a receipt was paid. Run it once, before
-- starting the 1.2.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.2.0.sql
--
-- It upgrades 1.1.x. Coming from an older version, run the earlier scripts
-- first.

BEGIN;

-- The cheque reminder, off until the user turns it on.
ALTER TABLE users
    ADD COLUMN app_cheques boolean NOT NULL DEFAULT false;

-- A receipt's invoice type from its QR code, and how it was paid.
ALTER TABLE expenses
    ADD COLUMN invoice_type smallint CHECK (invoice_type BETWEEN 0 AND 4),
    ADD COLUMN payment_methods text[] CHECK (payment_methods <@
        ARRAY['card', 'cheque', 'cash', 'instant', 'transfer', 'voucher', 'other']);

-- Payment plans and their installments; see docker/provision/01-schema.sql.
CREATE TABLE expense_plans (
    expense_id    uuid PRIMARY KEY,
    household_id  uuid NOT NULL,
    method        text NOT NULL CHECK (method IN ('card', 'cheques', 'deferred', 'other')),
    fee           bigint NOT NULL DEFAULT 0 CHECK (fee >= 0),
    bank          text CHECK (bank <> ''),
    created_at    timestamptz NOT NULL DEFAULT now(),
    UNIQUE (expense_id, household_id),
    FOREIGN KEY (expense_id, household_id) REFERENCES expenses (id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE
);

CREATE TABLE expense_installments (
    expense_id    uuid NOT NULL,
    household_id  uuid NOT NULL,
    n             smallint NOT NULL CHECK (n BETWEEN 1 AND 36),
    due_on        date NOT NULL,
    weight        bigint NOT NULL CHECK (weight > 0),
    amount        bigint NOT NULL CHECK (amount >= 0),
    fee           bigint NOT NULL DEFAULT 0 CHECK (fee >= 0),
    cheque_number text CHECK (cheque_number <> ''),
    uncashed      boolean NOT NULL DEFAULT false,
    reminded_at   timestamptz,
    PRIMARY KEY (expense_id, n),
    FOREIGN KEY (expense_id, household_id) REFERENCES expense_plans (expense_id, household_id)
        ON UPDATE CASCADE ON DELETE CASCADE
);
CREATE INDEX expense_installments_household_due_idx ON expense_installments (household_id, due_on);

-- A cheque can be cashed tomorrow.
ALTER TABLE notifications
    ADD COLUMN installment_n smallint,
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check
        CHECK (kind IN ('monthly_report', 'expense_assigned', 'data_export', 'expense_split', 'app_updated', 'cheque_due')),
    ADD CONSTRAINT notifications_check5
        CHECK (kind <> 'cheque_due' OR (expense_id IS NOT NULL AND installment_n IS NOT NULL));

-- PowerSync syncs expenses; its role and publication get the plans too.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'powersync_role') THEN
        GRANT SELECT ON expense_plans, expense_installments TO powersync_role;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_publication WHERE pubname = 'powersync') THEN
        ALTER PUBLICATION powersync ADD TABLE expense_plans, expense_installments;
    END IF;
END
$$;

COMMIT;
