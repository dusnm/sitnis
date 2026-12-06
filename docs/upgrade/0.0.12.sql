-- Upgrade an existing database to 0.0.12: category groups. Run it once,
-- before starting the 0.0.12 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/0.0.12.sql
--
-- Every household gets the 13 default groups (pkg/taxonomy Groups), and
-- every category goes into one: a built-in category into its default
-- group, a household's own into Ostalo. Expenses and items are untouched.
-- Coming from 0.0.7 or older, run 0.0.5.sql and 0.0.8.sql first.

BEGIN;

CREATE TABLE category_groups (
    id            uuid PRIMARY KEY DEFAULT uuidv7(),
    household_id  uuid NOT NULL REFERENCES households (id) ON DELETE CASCADE,
    name          text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 60),
    code          smallint CHECK (code BETWEEN 1 AND 13),
    UNIQUE (household_id, name),
    UNIQUE (household_id, code),
    UNIQUE (id, household_id)
);

-- The default groups, for every household.
INSERT INTO category_groups (household_id, name, code)
SELECT h.id, g.name, g.code
FROM households h
CROSS JOIN (VALUES
        (1, 'Namirnice'),
        (2, 'Alkohol i duvan'),
        (3, 'Higijena i kućna hemija'),
        (4, 'Deca'),
        (5, 'Ljubimci'),
        (6, 'Odeća i obuća'),
        (7, 'Dom i tehnika'),
        (8, 'Zdravlje'),
        (9, 'Obrazovanje i slobodno vreme'),
        (10, 'Prevoz'),
        (11, 'Kafići i restorani'),
        (12, 'Računi i komunalije'),
        (13, 'Ostalo')
    ) AS g (code, name);

ALTER TABLE categories ADD COLUMN group_id uuid;

-- Built-in categories into their default group, the rest into Ostalo.
UPDATE categories c
SET group_id = g.id
FROM category_groups g
WHERE g.household_id = c.household_id
  AND g.code = COALESCE((
    SELECT m.grp FROM (VALUES
        (1, 1),
        (2, 1),
        (3, 1),
        (4, 1),
        (5, 1),
        (6, 1),
        (7, 1),
        (8, 1),
        (9, 1),
        (10, 1),
        (11, 1),
        (12, 1),
        (13, 1),
        (14, 1),
        (15, 1),
        (16, 1),
        (17, 1),
        (18, 1),
        (24, 2),
        (32, 2),
        (19, 3),
        (20, 3),
        (21, 3),
        (22, 4),
        (23, 4),
        (35, 4),
        (25, 5),
        (26, 6),
        (27, 7),
        (28, 7),
        (29, 8),
        (30, 9),
        (34, 9),
        (31, 10),
        (36, 10),
        (33, 11),
        (37, 12),
        (38, 12)
    ) AS m (cat, grp) WHERE m.cat = c.code), 13);

ALTER TABLE categories
    ALTER COLUMN group_id SET NOT NULL,
    ADD FOREIGN KEY (group_id, household_id) REFERENCES category_groups (id, household_id)
        DEFERRABLE INITIALLY DEFERRED;
CREATE INDEX categories_group_idx ON categories (group_id);

-- PowerSync syncs categories; its role and publication get the groups too.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'powersync_role') THEN
        GRANT SELECT ON category_groups TO powersync_role;
    END IF;
    IF EXISTS (SELECT 1 FROM pg_publication WHERE pubname = 'powersync') THEN
        ALTER PUBLICATION powersync ADD TABLE category_groups;
    END IF;
END
$$;

-- Learning category choices: a new automatic source, and the choices.
ALTER TABLE expense_items DROP CONSTRAINT expense_items_category_source_check,
    ADD CONSTRAINT expense_items_category_source_check
        CHECK (category_source IN ('user', 'learned', 'price_list', 'shop'));

CREATE TABLE category_choices (
    item_id    uuid PRIMARY KEY REFERENCES expense_items (id) ON DELETE CASCADE,
    name_key   text NOT NULL,
    chosen_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX category_choices_name_key_idx ON category_choices (name_key);
CREATE INDEX category_choices_name_gin_idx ON category_choices USING gin (name_key gin_trgm_ops);
-- The earlier choices are filled in by the server when it starts.

COMMIT;
