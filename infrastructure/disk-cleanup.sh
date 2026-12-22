#!/bin/bash
# Weekly Docker disk cleanup
# Installed as a cron job: 0 3 * * 0 /opt/tradingsandbox/infrastructure/disk-cleanup.sh
#
# Removes dangling images, build cache, and stopped containers
# to prevent the EC2 instance's disk from filling up.

set -euo pipefail

LOG="/var/log/tradingsandbox-cleanup.log"

log() {
    echo "$(date -Iseconds) $1" >> "$LOG"
}

BEFORE=$(docker system df --format '{{.Size}}' 2>/dev/null | head -1)
log "START disk cleanup (images size before: ${BEFORE:-unknown})"

# Remove dangling images (untagged, not used by any container)
docker image prune -f >> /dev/null 2>&1

# Remove build cache older than 7 days
docker builder prune -f --filter "until=168h" >> /dev/null 2>&1

# Remove stopped containers (shouldn't exist with restart: unless-stopped, but just in case)
docker container prune -f >> /dev/null 2>&1

AFTER=$(docker system df --format '{{.Size}}' 2>/dev/null | head -1)
log "DONE disk cleanup (images size after: ${AFTER:-unknown})"

# Rotate log if > 1MB
if [ -f "$LOG" ] && [ "$(stat -c%s "$LOG" 2>/dev/null || stat -f%z "$LOG" 2>/dev/null)" -gt 1048576 ]; then
    mv "$LOG" "${LOG}.old"
fi
