-- Upgrade an existing database to 1.11.0: search that understands
-- Serbian (either script, any form of a word), with indexes so it stays
-- fast as receipts pile up.
--
-- `sitnis migrate` (and `sitnisctl upgrade`) runs it for you. To run it by
-- hand instead, once, before starting the 1.11.0 image:
--
--   docker compose -f docker/prod/docker-compose.yml exec -T db \
--     psql -U sitnis -d sitnis -v ON_ERROR_STOP=1 < docs/upgrade/1.11.0.sql
--
-- It upgrades 1.10.x. Coming from an older version, run the earlier scripts
-- first.

BEGIN;

-- See docker/provision/01-schema.sql.
-- Searching names (pkg/repositories/expenses/match.go): sitnis_fold
-- writes a name in plain Latin (Serbian Cyrillic as Latin, without
-- diacritics, Đ as Dj), sitnis_words is its words through the Serbian
-- stemmer, punctuation as spaces. Both are IMMUTABLE so the indexes below
-- can keep their results; the code calls them by name, so the queries and
-- the indexes can't drift apart. foldText in match.go folds what was
-- typed the same way.
CREATE FUNCTION sitnis_fold(t text) RETURNS text
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    RETURN replace(replace(translate(
        replace(replace(replace(replace(replace(replace(t,
            'Љ', 'Lj'), 'љ', 'lj'), 'Њ', 'Nj'), 'њ', 'nj'), 'Џ', 'Dz'), 'џ', 'dz'),
        'АБВГДЂЕЖЗИЈКЛМНОПРСТЋУФХЦЧШабвгдђежзијклмнопрстћуфхцчшČĆŽŠčćžš',
        'ABVGDĐEZZIJKLMNOPRSTCUFHCCSabvgdđezzijklmnoprstcufhccsCCZScczs'),
        'Đ', 'Dj'), 'đ', 'dj');

CREATE FUNCTION sitnis_words(t text) RETURNS tsvector
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    RETURN to_tsvector('serbian'::regconfig, regexp_replace(sitnis_fold(t), '[^a-zA-Z0-9]+', ' ', 'g'));

-- A name matches by its stemmed words (@@) or by containing what was
-- typed (ILIKE '%…%', which trigrams answer from three characters on).
-- Each side of that OR needs its index for either to be used.
CREATE INDEX expense_items_name_words_idx ON expense_items USING gin (sitnis_words(name));
CREATE INDEX expense_items_name_trgm_idx ON expense_items USING gin (sitnis_fold(name) gin_trgm_ops);
CREATE INDEX expenses_merchant_words_idx ON expenses USING gin (sitnis_words(merchant));
CREATE INDEX expenses_merchant_trgm_idx ON expenses USING gin (sitnis_fold(merchant) gin_trgm_ops);

COMMIT;
