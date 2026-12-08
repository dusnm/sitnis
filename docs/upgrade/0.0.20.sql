-- Upgrade an existing database to 0.0.20: expenses added for another
-- household member. Run it once, before starting the 0.0.20 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/0.0.20.sql
--
-- Every existing expense was added by its owner. Coming from 0.0.18 or
-- older, run the earlier scripts first.

BEGIN;

-- Who entered an expense, apart from whose it is.
ALTER TABLE expenses ADD COLUMN added_by uuid REFERENCES users (id) ON DELETE SET NULL;
UPDATE expenses SET added_by = owner_id;

-- Given to another member, an expense's items follow.
ALTER TABLE expense_items
    DROP CONSTRAINT expense_items_expense_id_owner_id_fkey,
    ADD CONSTRAINT expense_items_expense_id_owner_id_fkey FOREIGN KEY (expense_id, owner_id)
        REFERENCES expenses (id, owner_id) ON UPDATE CASCADE ON DELETE CASCADE;

-- An expense's owner is a member of its household. It always has been
-- (expenses move with their owners); stop with a message if not.
DO $$
DECLARE n bigint;
BEGIN
    SELECT count(*) INTO n FROM expenses e
    WHERE NOT EXISTS (SELECT 1 FROM household_members m WHERE m.user_id = e.owner_id AND m.household_id = e.household_id);
    IF n > 0 THEN
        RAISE EXCEPTION '% expenses belong to someone outside their household; nothing was changed', n;
    END IF;
END $$;

ALTER TABLE household_members ADD UNIQUE (user_id, household_id);
ALTER TABLE expenses ADD CONSTRAINT expenses_owner_member_fkey FOREIGN KEY (owner_id, household_id)
    REFERENCES household_members (user_id, household_id) DEFERRABLE INITIALLY DEFERRED;

-- "Someone added an expense for you."
ALTER TABLE notifications
    ADD COLUMN expense_id uuid REFERENCES expenses (id) ON DELETE CASCADE,
    ADD COLUMN actor_id uuid REFERENCES users (id) ON DELETE SET NULL,
    DROP CONSTRAINT notifications_kind_check,
    ADD CONSTRAINT notifications_kind_check CHECK (kind IN ('monthly_report', 'expense_assigned')),
    ADD CHECK (kind <> 'expense_assigned' OR expense_id IS NOT NULL);

COMMIT;
