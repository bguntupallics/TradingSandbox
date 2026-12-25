#!/bin/bash
set -euo pipefail

# Generates .env.prod from the secrets in AWS SSM Parameter Store and the image tags
# of the version that is checked out. Run this before docker-compose up.

REGION="us-west-2"
SSM_PATH="/tradingsandbox/prod/"
APP_DIR="/opt/tradingsandbox"
ENV_FILE="$APP_DIR/.env.prod"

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

NEW_FILE=$(mktemp "$ENV_FILE.XXXXXX") # readable only by its owner
trap 'rm -f "$NEW_FILE"' EXIT

# Parse JSON into KEY=VALUE lines
# Strip the path prefix to get the env var name
echo "$PARAMS" | python3 -c "
import json, sys
params = json.load(sys.stdin)
for p in params:
    name = p['Name'].split('/')[-1]
    value = p['Value']
    print(f\"{name}={value}\")
" > "$NEW_FILE"

# Images are tagged by the contents of their folder; see .github/workflows/deploy.yml
API_TAG=$(git -C "$APP_DIR" rev-parse HEAD:TradingSandbox-Go-API)
DATA_ACQ_TAG=$(git -C "$APP_DIR" rev-parse HEAD:DataAcquisition)
FRONTEND_TAG=$(git -C "$APP_DIR" rev-parse HEAD:TradingSandbox-FrontEnd)
cat >> "$NEW_FILE" <<EOF
API_TAG=$API_TAG
DATA_ACQ_TAG=$DATA_ACQ_TAG
FRONTEND_TAG=$FRONTEND_TAG
EOF

# Replaced in one step, so nothing ever reads a half-written file
mv "$NEW_FILE" "$ENV_FILE"

PARAM_COUNT=$(echo "$PARAMS" | python3 -c "import json,sys; print(len(json.load(sys.stdin)))")
echo "Wrote ${PARAM_COUNT} parameters to ${ENV_FILE}"
