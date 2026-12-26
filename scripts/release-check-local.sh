#!/bin/sh
set -eu

# Use a new database even when the developer has a test DSN in their shell.
password=$(node -p "require('node:crypto').randomBytes(24).toString('hex')")
container=$(POSTGRES_PASSWORD="$password" docker run --rm --detach \
  --publish 127.0.0.1::5432 --env POSTGRES_PASSWORD \
  --env POSTGRES_USER=sweet_admin --env POSTGRES_DB=sweet_admin postgres:16-alpine)
trap 'docker stop "$container" >/dev/null' EXIT
trap 'exit 1' HUP INT TERM

# The entrypoint's temporary initialization server only accepts Unix sockets.
attempts=0
until docker exec "$container" pg_isready -q -h 127.0.0.1 -U sweet_admin -d sweet_admin; do
  attempts=$((attempts + 1))
  if [ "$attempts" -ge 60 ]; then
    echo "Temporary PostgreSQL did not become ready within 60 attempts" >&2
    exit 1
  fi
  sleep 1
done
address=$(docker port "$container" 5432/tcp)
case "$address" in
  127.0.0.1:*) ;;
  *) echo "Unexpected PostgreSQL port mapping: $address" >&2; exit 1 ;;
esac

yarn --cwd frontend install --frozen-lockfile
# Do not pass the password on the command line or inherit a command-line DSN.
export PGPASSWORD="$password"
export SWEET_TEST_POSTGRES_DSN="postgresql://sweet_admin@$address/sweet_admin?sslmode=disable"
MAKEFLAGS= make release-check
