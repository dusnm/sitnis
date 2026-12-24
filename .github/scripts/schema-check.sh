#!/bin/sh
# Checks that an upgraded database has the same schema as a fresh one:
# one made from the previous release's docker/provision/01-schema.sql and
# brought up to date with `sitnis migrate` must match one made from this
# checkout's. This catches a schema change in 01-schema.sql without an
# upgrade script (or the other way round).
#
#   .github/scripts/schema-check.sh postgres://sitnis:sitnis@localhost:5432/sitnis [PREVIOUS_TAG]
#
# The URL is a database whose user may create databases; the check makes
# two scratch databases beside it and drops them afterwards. psql comes from
# the postgres:18-alpine image, so the host needs only Docker. Column order
# is ignored (ALTER TABLE adds columns at the end).
set -eu

url=${1:?give the database URL}
prev=${2:-$(git describe --tags --abbrev=0 --match 'v[0-9]*' HEAD^ 2>/dev/null)}
test -n "$prev" || { echo "no previous release tag" >&2; exit 2; }

psql() { docker run --rm -i --network host postgres:18-alpine psql -v ON_ERROR_STOP=1 -q "$@"; }
db_url() { printf '%s' "$url" | sed -E "s|/[^/?]+(\?.*)?$|/$1\1|"; }

fresh=schema_check_fresh
upgraded=schema_check_upgraded
cleanup() {
	psql "$url" -c "DROP DATABASE IF EXISTS $fresh" -c "DROP DATABASE IF EXISTS $upgraded" >/dev/null 2>&1 || true
}
trap cleanup EXIT
cleanup
psql "$url" -c "CREATE DATABASE $fresh" -c "CREATE DATABASE $upgraded"

echo "fresh: docker/provision/01-schema.sql of this checkout"
psql "$(db_url $fresh)" < docker/provision/01-schema.sql

echo "upgraded: 01-schema.sql of $prev, then sitnis migrate"
git show "$prev:docker/provision/01-schema.sql" | psql "$(db_url $upgraded)"
# A server of that release ran on it: app_state (1.1.0 and later) is
# where the baseline comes from, as on a real server.
if [ "$(psql "$(db_url $upgraded)" -At -c "SELECT to_regclass('app_state') IS NOT NULL")" = t ]; then
	psql "$(db_url $upgraded)" -c "INSERT INTO app_state (announced_version) VALUES ('${prev#v}') ON CONFLICT DO NOTHING"
	APP_DATABASE_URL=$(db_url $upgraded) go run . migrate
else
	APP_DATABASE_URL=$(db_url $upgraded) go run . migrate -baseline "${prev#v}"
fi

# Everything that makes up the schema, in an order of its own.
fingerprint() {
	psql "$1" -At <<'SQL'
SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' ' || coalesce(character_maximum_length::text, '') ||
       ' null=' || is_nullable || ' default=' || coalesce(column_default, '')
  FROM information_schema.columns WHERE table_schema = 'public'
UNION ALL
SELECT 'constraint ' || conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid)
  FROM pg_constraint WHERE connamespace = 'public'::regnamespace
UNION ALL
SELECT 'index ' || indexdef FROM pg_indexes WHERE schemaname = 'public'
UNION ALL
SELECT 'function ' || p.oid::regprocedure || ' ' || md5(pg_get_functiondef(p.oid))
  FROM pg_proc p WHERE p.pronamespace = 'public'::regnamespace AND p.prokind IN ('f', 'p')
UNION ALL
SELECT 'trigger ' || tgrelid::regclass || ' ' || pg_get_triggerdef(oid)
  FROM pg_trigger WHERE NOT tgisinternal
UNION ALL
SELECT 'view ' || viewname || ' ' || md5(definition) FROM pg_views WHERE schemaname = 'public'
UNION ALL
SELECT 'type ' || t.typname || ' ' || string_agg(e.enumlabel, ',' ORDER BY e.enumsortorder)
  FROM pg_type t JOIN pg_enum e ON e.enumtypid = t.oid GROUP BY t.typname
UNION ALL
SELECT 'migration ' || version FROM schema_migrations
ORDER BY 1;
SQL
}

dir=$(mktemp -d)
fingerprint "$(db_url $fresh)" > "$dir/fresh"
fingerprint "$(db_url $upgraded)" > "$dir/upgraded"
if ! diff -u "$dir/fresh" "$dir/upgraded"; then
	echo "The upgraded schema differs from the fresh one (- fresh, + upgraded from $prev)." >&2
	exit 1
fi
echo "ok: $(wc -l < "$dir/fresh") schema objects match"
