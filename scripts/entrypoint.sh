#!/bin/sh
set -eu

export DATA_DIR="${DATA_DIR:-/data}"
mkdir -p "${DATA_DIR}"

# Local / volume mode: when LITESTREAM_GCS_BUCKET is unset, run the Go server
# directly against DATA_DIR with zero Litestream overhead or cloud credentials.
if [ -z "${LITESTREAM_GCS_BUCKET:-}" ]; then
  exec /app/server "$@"
fi

export LITESTREAM_GCS_PATH="${LITESTREAM_GCS_PATH:-site.db}"
DB_PATH="${DATA_DIR}/site.db"

echo "[entrypoint] Restoring SQLite database from gs://${LITESTREAM_GCS_BUCKET}/${LITESTREAM_GCS_PATH} (if needed)..."
litestream restore -if-db-not-exists -if-replica-exists -config /etc/litestream.yml "${DB_PATH}"

echo "[entrypoint] Starting Litestream continuous replication wrapping /app/server..."
exec litestream replicate -config /etc/litestream.yml -exec "/app/server"
