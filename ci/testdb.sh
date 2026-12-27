#!/usr/bin/env bash
# Create the template database of the tests, nerdz_test_template: the current NERDZ schema
# (nerdzeu/docker), the migrations of this repository and the test data of nerdzeu/nerdz-test-db.
# Then write the configuration the tests read (CONF_FILE): ci/test.sh copies the template into
# the database nerdz_test before each package, since the tests change the data. Locally:
#
#   docker run -d --name nerdz-api-test -e POSTGRES_PASSWORD=postgres -p 127.0.0.1:5432:5432 postgres:18.7-trixie
#   git clone --depth 1 --recurse-submodules https://github.com/nerdzeu/nerdz.eu ../nerdz.eu   # NERDZPath: languages, templates
#   ci/testdb.sh ../nerdz.eu > /tmp/nerdz-api-test.json
#   CONF_FILE=/tmp/nerdz-api-test.json ci/test.sh
#
# PGHOST, PGPORT, PGUSER and PGPASSWORD select the server (default: localhost:5432,
# postgres/postgres): its databases nerdz_test_template and nerdz_test are dropped and created again.
set -euo pipefail
cd "$(dirname "$0")/.."

nerdz_path=$(cd "${1:?usage: $0 <checkout of nerdz.eu>}" && pwd)
export PGHOST=${PGHOST:-localhost} PGPORT=${PGPORT:-5432} PGUSER=${PGUSER:-postgres} PGPASSWORD=${PGPASSWORD:-postgres}

# pinned: bump them to test against a newer schema or data
docker_rev=c9ca48bcbc8a82b265c4b1b429abe45b1485be54
testdb_rev=0792506476c8563134b022c9d35bed5ec24493ac

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
curl -fsSL --retry 5 --retry-connrefused -o "$tmp/schema.sql" "https://raw.githubusercontent.com/nerdzeu/docker/$docker_rev/postgres/init/create/schema.pgsql"
curl -fsSL --retry 5 --retry-connrefused -o "$tmp/testdb.sql" "https://raw.githubusercontent.com/nerdzeu/nerdz-test-db/$testdb_rev/testdb.sql"

psql() { command psql -v ON_ERROR_STOP=1 -q "$@"; }

psql -d postgres >&2 <<'SQL'
DROP DATABASE IF EXISTS nerdz_test;
DROP DATABASE IF EXISTS nerdz_test_template;
DO $$ BEGIN
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'nerdz') THEN
        CREATE ROLE nerdz;
    END IF;
END $$;
ALTER ROLE nerdz LOGIN PASSWORD 'nerdz';
CREATE DATABASE nerdz_test_template OWNER nerdz;
SQL

psql -d nerdz_test_template -f "$tmp/schema.sql" >&2
for migration in db/migrations/*.sql; do
    psql -d nerdz_test_template -f "$migration" >&2
done
psql -d nerdz_test_template -Atc "SELECT table_name, column_name FROM information_schema.columns WHERE table_schema = 'public'" \
    | tr '|' ' ' > "$tmp/columns.txt"
python3 ci/testdata.py "$tmp/testdb.sql" "$tmp/columns.txt" > "$tmp/data.sql"
psql -d nerdz_test_template -f "$tmp/data.sql" >&2

cat <<JSON
{
    "DbUsername": "nerdz",
    "DbPassword": "nerdz",
    "DbName": "nerdz_test",
    "DbHost": "$PGHOST",
    "DbPort": $PGPORT,
    "DbSSLMode": "disable",
    "DbMaxConnections": 1,
    "NERDZPath": "$nerdz_path/",
    "NERDZHost": "www.nerdz.eu",
    "EnableLog": false,
    "Host": "api.nerdz.eu",
    "Scheme": "https",
    "Port": 8080
}
JSON
