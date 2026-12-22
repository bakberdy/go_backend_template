#!/usr/bin/env bash
# Imports 1,000,000 user IDs twice and measures lookups during the second
# import. Needs the database of docker-compose.yml. Takes about a minute.
#
# It guards against slow query plans, which appear only in large groups.
set -euo pipefail
cd "$(dirname "$0")/../.."

work=$(mktemp -d)
database=load_test
url=http://127.0.0.1:18081
server=

cleanup() {
  [[ -z "$server" ]] || { kill "$server" 2>/dev/null; wait "$server" 2>/dev/null; } || true
  docker compose exec -T database dropdb --if-exists -U usergroup "$database"
  rm -rf "${work:?}"
}
trap cleanup EXIT

go build -o "$work/server" ./cmd/server
ids() { awk -v from="$1" 'BEGIN { for (i = 0; i < 1000000; i++) printf "user-%d\n", from + i }'; }
ids 1 > "$work/first.txt"
ids 500001 > "$work/second.txt"

docker compose exec -T database createdb -U usergroup "$database"
ENVIRONMENT=development AUTH_MODE=none HTTP_ADDR=127.0.0.1:18081 \
  DATABASE_URL="postgres://usergroup:usergroup@127.0.0.1:5441/$database" \
  "$work/server" > "$work/server.log" &
server=$!
curl -sf --retry 30 --retry-delay 1 --retry-connrefused "$url/readyz"
curl -sSf -o /dev/null -H 'Content-Type: application/json' -d '{"key":"big","name":"Big"}' "$url/admin/groups"

upload() { # mode file
  curl -sSf -m 60 -H 'Content-Type: text/plain' --data-binary "@$2" \
    "$url/admin/groups/big/imports?mode=$1" | sed -E 's/^\{"id":"([^"]+)".*/\1/'
}
confirm() { # import ID
  curl -sSf -m 60 -o /dev/null -w 'confirm: %{time_total}s\n' -X POST "$url/admin/groups/big/imports/$1/confirm"
}

first=$(upload add "$work/first.txt")
confirm "$first"
second=$(upload replace "$work/second.txt")
confirm "$second" &
confirming=$!
while kill -0 "$confirming" 2>/dev/null; do
  curl -sSf -o /dev/null -w '%{time_total}\n' "$url/internal/users/user-750000/groups" >> "$work/lookups"
done
wait "$confirming"
sort -n "$work/lookups" | awk '{ t[NR] = $1 }
  END { print "lookups during confirm: " NR ", p95 " t[int(NR * .95)] "s, max " t[NR] "s" }'

curl -sSf -m 60 -o "$work/download.txt" "$url/admin/groups/big/members.txt"
LC_ALL=C sort "$work/second.txt" | cmp - "$work/download.txt"
echo "the downloaded file equals the uploaded one"
echo "server memory: $(( $(ps -o rss= -p "$server") / 1024 )) MB"
