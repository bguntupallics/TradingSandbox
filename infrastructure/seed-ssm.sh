#!/bin/bash
set -euo pipefail

# One-time migration: read existing .env.prod and populate SSM Parameter Store.
# Run this locally (or on the EC2 instance) once, then delete the static .env.prod.
#
# Usage: ./seed-ssm.sh <path-to-.env.prod>
# Example: ./seed-ssm.sh /opt/tradingsandbox/.env.prod

REGION="us-west-2"
SSM_PREFIX="/tradingsandbox/prod"

ENV_FILE="${1:-}"
if [ -z "$ENV_FILE" ]; then
  echo "Usage: ./seed-ssm.sh <path-to-.env.prod>"
  exit 1
fi

if [ ! -f "$ENV_FILE" ]; then
  echo "ERROR: File not found: $ENV_FILE" >&2
  exit 1
fi

# Keys that should be stored as SecureString (encrypted with default aws/ssm KMS key)
SECURE_KEYS="POSTGRES_PASSWORD JWT_SECRET ADMIN_PASSWORD FASTAPI_ACCESS_KEY ALPACA_API_KEY ALPACA_API_SECRET GOOGLE_CLIENT_ID GOOGLE_CLIENT_SECRET ACCESS_KEY_HASH"

# Keys to store (secrets + non-secret config that the fetch script needs)
ALL_KEYS="$SECURE_KEYS VITE_API_BASE_URL"

echo "Seeding SSM parameters from $ENV_FILE..."
echo ""

COUNT=0
while IFS='=' read -r key value; do
  # Skip empty lines and comments
  [[ -z "$key" || "$key" =~ ^# ]] && continue

  # Strip surrounding quotes from value
  value="${value%\"}"
  value="${value#\"}"
  value="${value%\'}"
  value="${value#\'}"

  # Only store keys we care about
  if ! echo "$ALL_KEYS" | grep -qw "$key"; then
    echo "  SKIP: $key (not in target list)"
    continue
  fi

  # Determine type
  if echo "$SECURE_KEYS" | grep -qw "$key"; then
    PARAM_TYPE="SecureString"
  else
    PARAM_TYPE="String"
  fi

  echo "  PUT: ${SSM_PREFIX}/${key} (${PARAM_TYPE})"
  aws ssm put-parameter \
    --name "${SSM_PREFIX}/${key}" \
    --value "$value" \
    --type "$PARAM_TYPE" \
    --overwrite \
    --region "$REGION" \
    > /dev/null

  COUNT=$((COUNT + 1))
done < "$ENV_FILE"

echo ""
echo "Done. Stored ${COUNT} parameters in SSM under ${SSM_PREFIX}/"
