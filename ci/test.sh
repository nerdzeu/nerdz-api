#!/usr/bin/env bash
# Run the tests, each package on a fresh copy of the test database: ci/testdb.sh creates the
# template and writes the configuration, which CONF_FILE names. Arguments go to go test.
#
#   CONF_FILE=/tmp/nerdz-api-test.json ci/test.sh -race
set -euo pipefail
cd "$(dirname "$0")/.."
: "${CONF_FILE:?CONF_FILE: the configuration written by ci/testdb.sh}"
export PGHOST=${PGHOST:-localhost} PGPORT=${PGPORT:-5432} PGUSER=${PGUSER:-postgres} PGPASSWORD=${PGPASSWORD:-postgres}

for pkg in $(go list ./...); do
    psql -v ON_ERROR_STOP=1 -q -d postgres <<'SQL'
DROP DATABASE IF EXISTS nerdz_test;
CREATE DATABASE nerdz_test OWNER nerdz TEMPLATE nerdz_test_template;
ALTER DATABASE nerdz_test SET timezone = 'UTC';
SQL
    go test "$@" "$pkg"
done
