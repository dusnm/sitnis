#!/bin/sh
# Prepares the database as a PowerSync source database, following
# PowerSync's self-hosted Postgres setup. Runs after 01-schema.sql.
#
# Only the tables clients sync are readable by PowerSync and published.
# users, auth and sessions (password hashes, TOTP keys, token hashes) must never reach
# PowerSync or clients.
#
# The postgres image runs this only when the data volume is empty. To run
# it again, reset the volume: docker compose -f docker/docker-compose.yml down -v
set -eu

psql -v ON_ERROR_STOP=1 \
	-v pw="$POWERSYNC_DB_PASSWORD" \
	--username "$POSTGRES_USER" \
	--dbname "$POSTGRES_DB" <<-'EOSQL'
	BEGIN;

	CREATE ROLE powersync_role WITH REPLICATION BYPASSRLS LOGIN PASSWORD :'pw';

	-- Keep this list and the publication in sync with the tables PowerSync
	-- sync rules use.
	GRANT SELECT ON
		households, household_members, category_groups, categories, expenses, expense_items, expense_splits,
		expense_plans, expense_installments
		TO powersync_role;

	-- PowerSync requires this exact name.
	CREATE PUBLICATION powersync FOR TABLE
		households, household_members, category_groups, categories, expenses, expense_items, expense_splits,
		expense_plans, expense_installments;

	COMMIT;
EOSQL
