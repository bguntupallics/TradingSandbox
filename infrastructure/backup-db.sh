#!/bin/bash
# Automated PostgreSQL backup to S3
# Scheduled in infrastructure/cron/tradingsandbox
#
# Runs pg_dump inside the postgres container, compresses the output,
# uploads to S3, and removes backups older than 7 days.

set -euo pipefail
umask 077 # the dump contains user data

LOG="/var/log/tradingsandbox-backup.log"
S3_BUCKET="tradingsandbox-backups"
S3_PREFIX="db-backups"
REGION="us-west-2"
CONTAINER="postgres"
DB_NAME="tradingsandbox"
RETENTION_DAYS=7

TIMESTAMP=$(date +%Y-%m-%d_%H%M%S)
DUMP_FILE="/tmp/tradingsandbox_${TIMESTAMP}.sql.gz"

log() {
    echo "$(date -Iseconds) $1" >> "$LOG"
}

cleanup() {
    rm -f "$DUMP_FILE"
}
trap cleanup EXIT
trap 'log "ERROR: backup failed on line $LINENO"' ERR

# Verify container is running
if ! docker inspect --format='{{.State.Status}}' "$CONTAINER" 2>/dev/null | grep -q running; then
    log "ERROR: $CONTAINER is not running, skipping backup"
    exit 1
fi

# Run pg_dump inside the container and compress
log "START backup ${TIMESTAMP}"
docker exec "$CONTAINER" pg_dump -U "${POSTGRES_USER:-tradingsandbox}" "$DB_NAME" | gzip > "$DUMP_FILE"

DUMP_SIZE=$(stat -c%s "$DUMP_FILE" 2>/dev/null || stat -f%z "$DUMP_FILE" 2>/dev/null)
log "Dump created: ${DUMP_SIZE} bytes (compressed)"

# Upload to S3
S3_KEY="${S3_PREFIX}/${TIMESTAMP}.sql.gz"
aws s3 cp "$DUMP_FILE" "s3://${S3_BUCKET}/${S3_KEY}" --region "$REGION" --quiet
log "Uploaded to s3://${S3_BUCKET}/${S3_KEY}"

# Remove backups older than retention period
CUTOFF_DATE=$(date -d "-${RETENTION_DAYS} days" +%Y-%m-%d 2>/dev/null || date -v "-${RETENTION_DAYS}d" +%Y-%m-%d)
aws s3 ls "s3://${S3_BUCKET}/${S3_PREFIX}/" --region "$REGION" | while read -r line; do
    file_name=$(echo "$line" | awk '{print $4}')
    # Extract date from filename like 2026-12-21_040000.sql.gz
    file_date=$(echo "$file_name" | sed -n 's/^\([0-9]\{4\}-[0-9]\{2\}-[0-9]\{2\}\).*/\1/p')
    if [ -n "$file_date" ] && [[ "$file_date" < "$CUTOFF_DATE" ]]; then
        aws s3 rm "s3://${S3_BUCKET}/${S3_PREFIX}/${file_name}" --region "$REGION" --quiet
        log "Deleted old backup: ${file_name}"
    fi
done

log "DONE backup ${TIMESTAMP}"

# Rotate log if > 1MB
if [ -f "$LOG" ] && [ "$(stat -c%s "$LOG" 2>/dev/null || stat -f%z "$LOG" 2>/dev/null)" -gt 1048576 ]; then
    mv "$LOG" "${LOG}.old"
fi
