#!/bin/bash
# Health watchdog for TradingSandbox Docker containers
# Scheduled in infrastructure/cron/tradingsandbox
#
# Silently checks each container's health status and restarts unhealthy or
# stopped ones. Alerting is handled separately by canary.sh.
# Logs actions to /var/log/tradingsandbox-watchdog.log

LOG="/var/log/tradingsandbox-watchdog.log"
COMPOSE_DIR="/opt/tradingsandbox"
COMPOSE_FILE="docker-compose.prod.yml"
ENV_FILE=".env.prod"

# Build compose command (include CloudWatch override if present)
COMPOSE_CMD="docker-compose -f $COMPOSE_FILE"
if [ -f "$COMPOSE_DIR/docker-compose.cloudwatch.yml" ]; then
    COMPOSE_CMD="$COMPOSE_CMD -f docker-compose.cloudwatch.yml"
fi
COMPOSE_CMD="$COMPOSE_CMD --env-file $ENV_FILE"

# Leave containers alone while deploy.sh is replacing them
exec 9<"$COMPOSE_DIR"
flock -n 9 || exit 0

CONTAINERS=("postgres" "api" "data-acq" "frontend")
RESTARTED=false

for name in "${CONTAINERS[@]}"; do
    status=$(docker inspect --format='{{.State.Status}}' "$name" 2>/dev/null)
    health=$(docker inspect --format='{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$name" 2>/dev/null)

    if [ -z "$status" ] || [ "$status" = "exited" ] || [ "$status" = "dead" ]; then
        echo "$(date -Iseconds) RESTART $name (status=$status)" >> "$LOG"
        cd "$COMPOSE_DIR" && $COMPOSE_CMD up -d "$name"
        RESTARTED=true
    elif [ "$health" = "unhealthy" ]; then
        echo "$(date -Iseconds) RESTART $name (unhealthy)" >> "$LOG"
        docker restart "$name"
        RESTARTED=true
    fi
done

if [ "$RESTARTED" = "false" ]; then
    # Only log a heartbeat once per hour to avoid filling the log
    minute=$(date +%M)
    if [ "$minute" = "00" ] || [ "$minute" = "01" ]; then
        echo "$(date -Iseconds) OK all containers healthy" >> "$LOG"
    fi
fi

# Rotate log if > 1MB
if [ -f "$LOG" ] && [ "$(stat -c%s "$LOG" 2>/dev/null || stat -f%z "$LOG" 2>/dev/null)" -gt 1048576 ]; then
    mv "$LOG" "${LOG}.old"
fi
