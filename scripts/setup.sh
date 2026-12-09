#!/usr/bin/env bash
set -euo pipefail

psql_path="$(command -v psql || true)"
if [[ -z "$psql_path" ]]; then
    for candidate in /opt/homebrew/opt/postgresql*/bin/psql /usr/local/opt/postgresql*/bin/psql /opt/homebrew/opt/libpq/bin/psql /usr/local/opt/libpq/bin/psql /Applications/Postgres.app/Contents/Versions/latest/bin/psql /Library/PostgreSQL/*/bin/psql /usr/lib/postgresql/*/bin/psql; do
        if [[ -x "$candidate" ]]; then
            psql_path="$candidate"
            break
        fi
    done
fi
if [[ -z "$psql_path" ]]; then
    echo "psql was not found. Install the PostgreSQL command-line tools or add the PostgreSQL bin directory to PATH." >&2
    exit 1
fi

read -r -p "PostgreSQL host [127.0.0.1]: " pg_host
pg_host="${pg_host:-127.0.0.1}"
read -r -p "PostgreSQL port [5432]: " pg_port
pg_port="${pg_port:-5432}"
case "$pg_port" in
    ''|0*|*[!0-9]*) echo "PostgreSQL port must be between 1 and 65535." >&2; exit 1 ;;
    *) ;;
esac
if [[ "$pg_port" -gt 65535 ]]; then
    echo "PostgreSQL port must be between 1 and 65535." >&2
    exit 1
fi
read -r -p "PostgreSQL admin user [postgres]: " admin_user
admin_user="${admin_user:-postgres}"
read -r -s -p "PostgreSQL admin password (leave empty if not required): " admin_password
echo
export PGPASSWORD="$admin_password"

run_psql() {
    "$psql_path" -w -h "$pg_host" -p "$pg_port" -U "$admin_user" -d postgres -v ON_ERROR_STOP=1 "$@"
}

if ! run_psql -Atc 'SELECT 1' >/dev/null; then
    echo "Could not connect to PostgreSQL. Check that the service is running and credentials are correct." >&2
    exit 1
fi

app_password="$(od -An -tx1 -N24 /dev/urandom | tr -d ' \n')"
role_exists="$(run_psql -Atc "SELECT 1 FROM pg_roles WHERE rolname = 'tugas4_app'")"
if [[ "$role_exists" = "1" ]]; then
    role_action="ALTER"
else
    role_action="CREATE"
fi
printf "%s ROLE tugas4_app WITH LOGIN PASSWORD '%s';\n" "$role_action" "$app_password" | run_psql -q -f - >/dev/null

database_exists="$(run_psql -Atc "SELECT 1 FROM pg_database WHERE datname = 'tugas4'")"
if [[ "$database_exists" = "1" ]]; then
    run_psql -q -c 'ALTER DATABASE tugas4 OWNER TO tugas4_app' >/dev/null
else
    run_psql -q -c 'CREATE DATABASE tugas4 OWNER tugas4_app' >/dev/null
fi

repo_root="$(cd "$(dirname "$0")/.." && pwd)"
env_file="$repo_root/.env"
umask 077
printf 'DATABASE_URL=postgres://tugas4_app:%s@%s:%s/tugas4?sslmode=disable\nCKKS_PROFILE=standard\n' "$app_password" "$pg_host" "$pg_port" > "$env_file"
echo "Setup complete. Start the server with: go run ./cmd/server"
