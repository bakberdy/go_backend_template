#!/usr/bin/env bash
# Measures GET /feature-toggles with signed-in users and group rules, first with
# a working user-group-service and then with one that hangs. Fails if 95% of the
# requests take longer than 100 ms. Needs the database of docker-compose.yml.
# Takes about a minute.
#
# Options go to main.go, for example: ./test/load/load_test.sh -rate 5000
set -euo pipefail
cd "$(dirname "$0")/../.."

work=$(mktemp -d)
address=postgres://featuretoggle:featuretoggle@127.0.0.1:5442

cleanup() {
  docker compose exec -T database dropdb --if-exists -U featuretoggle load_test_toggles
  docker compose exec -T database dropdb --if-exists -U featuretoggle load_test_groups
  rm -rf "${work:?}"
}
trap cleanup EXIT

go build -o "$work/toggles" ./cmd/server
go build -o "$work/load" ./test/load
(cd ../user-group-service && go build -o "$work/groups" ./cmd/server)
docker compose exec -T database createdb -U featuretoggle load_test_toggles
docker compose exec -T database createdb -U featuretoggle load_test_groups

"$work/load" -toggles "$work/toggles" -toggles-database "$address/load_test_toggles" \
  -groups "$work/groups" -groups-database "$address/load_test_groups" "$@"
