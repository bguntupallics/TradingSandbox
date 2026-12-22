#!/bin/bash
# Canary monitor for TradingSandbox
# Installed as a cron job: 0 * * * * /opt/tradingsandbox/infrastructure/canary.sh
#
# Hits the public health endpoint every 5 minutes and logs the result
# to CloudWatch Logs. Check status at your leisure with:
#   aws logs tail /tradingsandbox/canary --since 1h --region us-west-2

HEALTH_URL="https://bhargavguntupalli.com/actuator/health"
CW_LOG_GROUP="/tradingsandbox/canary"
CW_LOG_STREAM="status"
REGION="us-west-2"

# Check health endpoint (5-second timeout)
http_code=$(curl -s -o /dev/null -w "%{http_code}" --max-time 5 "$HEALTH_URL" 2>/dev/null || echo "000")
timestamp_ms=$(($(date +%s) * 1000))

if [ "$http_code" = "200" ]; then
    message="UP   | HTTP ${http_code} | ${HEALTH_URL}"
else
    message="DOWN | HTTP ${http_code} | ${HEALTH_URL}"
fi

# Ensure log group and stream exist (no-op if they already do)
aws logs create-log-group --log-group-name "$CW_LOG_GROUP" --region "$REGION" 2>/dev/null || true
aws logs create-log-stream --log-group-name "$CW_LOG_GROUP" --log-stream-name "$CW_LOG_STREAM" --region "$REGION" 2>/dev/null || true

# Get the upload sequence token for the stream
seq_token=$(aws logs describe-log-streams \
    --log-group-name "$CW_LOG_GROUP" \
    --log-stream-name-prefix "$CW_LOG_STREAM" \
    --region "$REGION" \
    --query 'logStreams[0].uploadSequenceToken' \
    --output text 2>/dev/null)

# Build put-log-events command
put_args=(
    --log-group-name "$CW_LOG_GROUP"
    --log-stream-name "$CW_LOG_STREAM"
    --log-events "timestamp=${timestamp_ms},message=${message}"
    --region "$REGION"
)
if [ -n "$seq_token" ] && [ "$seq_token" != "None" ]; then
    put_args+=(--sequence-token "$seq_token")
fi

aws logs put-log-events "${put_args[@]}" > /dev/null 2>&1 || true
