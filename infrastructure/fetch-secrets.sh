#!/bin/bash
set -euo pipefail

# Fetch secrets from AWS SSM Parameter Store and generate .env.prod
# Run this before docker-compose up to populate the environment file.

REGION="us-west-2"
SSM_PATH="/tradingsandbox/prod/"
ENV_FILE="/opt/tradingsandbox/.env.prod"

echo "Fetching secrets from SSM (${SSM_PATH})..."

# Fetch all parameters under the path, with decryption for SecureString
PARAMS=$(aws ssm get-parameters-by-path \
  --path "$SSM_PATH" \
  --with-decryption \
  --region "$REGION" \
  --query "Parameters[*].{Name:Name,Value:Value}" \
  --output json)

if [ -z "$PARAMS" ] || [ "$PARAMS" = "[]" ]; then
  echo "ERROR: No parameters found at ${SSM_PATH}" >&2
  exit 1
fi

# Parse JSON into KEY=VALUE lines
# Strip the path prefix to get the env var name
echo "$PARAMS" | python3 -c "
import json, sys
params = json.load(sys.stdin)
for p in params:
    name = p['Name'].split('/')[-1]
    value = p['Value']
    print(f\"{name}={value}\")
" > "$ENV_FILE"

chmod 600 "$ENV_FILE"

PARAM_COUNT=$(echo "$PARAMS" | python3 -c "import json,sys; print(len(json.load(sys.stdin)))")
echo "Wrote ${PARAM_COUNT} parameters to ${ENV_FILE}"
