#!/bin/bash
set -e

# TradingSandbox Manual Deploy Script
# Usage: ./deploy.sh [SERVER_IP]

SERVER_IP="${1:-}"
SERVER_USER="ec2-user"
APP_DIR="/opt/tradingsandbox"

if [ -z "$SERVER_IP" ]; then
    echo "Usage: ./deploy.sh <SERVER_IP>"
    echo "Example: ./deploy.sh 54.123.45.67"
    exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

echo "🚀 Deploying TradingSandbox to $SERVER_IP..."

# ---------------------------------------------------------------------------
# Integration tests — start services, run tests, tear down
# ---------------------------------------------------------------------------
echo ""
echo "🧪 Running integration tests before deploy..."

# Load env vars
ENV_FILE="$SCRIPT_DIR/TradingSandbox-Go-API/.env"
if [ -f "$ENV_FILE" ]; then
    set -a && . "$ENV_FILE" && set +a
fi

DATA_ENV="$SCRIPT_DIR/DataAcquisition/.env"
if [ -f "$DATA_ENV" ]; then
    set -a && . "$DATA_ENV" && set +a
fi

# Track whether we started services (so we only stop what we started)
STARTED_DB=false
STARTED_DATA=false
STARTED_API=false

cleanup_services() {
    echo ""
    echo "🧹 Stopping services started for tests..."
    if $STARTED_API; then
        kill "$API_PID" 2>/dev/null || true
        wait "$API_PID" 2>/dev/null || true
    fi
    if $STARTED_DATA; then
        kill "$DATA_PID" 2>/dev/null || true
        wait "$DATA_PID" 2>/dev/null || true
    fi
}

# 1. Postgres — start if not running
if ! lsof -ti:5432 >/dev/null 2>&1; then
    echo "   Starting PostgreSQL..."
    "$SCRIPT_DIR/builder" db-start
    STARTED_DB=true
else
    echo "   PostgreSQL already running"
fi

# 2. FastAPI (DataAcquisition) — start if not running
if ! curl -sf http://localhost:8000/health >/dev/null 2>&1; then
    echo "   Starting DataAcquisition..."
    cd "$SCRIPT_DIR/DataAcquisition"
    . venv/bin/activate
    uvicorn src.api:app --host 0.0.0.0 --port 8000 &
    DATA_PID=$!
    STARTED_DATA=true
    deactivate
    cd "$SCRIPT_DIR"

    # Wait for health
    for i in $(seq 1 30); do
        if curl -sf http://localhost:8000/health >/dev/null 2>&1; then break; fi
        sleep 1
    done
    if ! curl -sf http://localhost:8000/health >/dev/null 2>&1; then
        echo "❌ DataAcquisition failed to start"
        cleanup_services
        exit 1
    fi
else
    echo "   DataAcquisition already running"
fi

# 3. Go API — start if not running
if ! curl -sf http://localhost:8080/actuator/health >/dev/null 2>&1; then
    echo "   Starting Go API..."
    cd "$SCRIPT_DIR/TradingSandbox-Go-API"
    go run . &
    API_PID=$!
    STARTED_API=true
    cd "$SCRIPT_DIR"

    # Wait for health
    for i in $(seq 1 15); do
        if curl -sf http://localhost:8080/actuator/health >/dev/null 2>&1; then break; fi
        sleep 1
    done
    if ! curl -sf http://localhost:8080/actuator/health >/dev/null 2>&1; then
        echo "❌ Go API failed to start"
        cleanup_services
        exit 1
    fi
else
    echo "   Go API already running"
fi

echo "   All services ready — running tests..."
echo ""

# Run integration tests
cd "$SCRIPT_DIR/TradingSandbox-Go-API"
TEST_PASSED=true
if ! go test -tags integration -v -count=1 .; then
    TEST_PASSED=false
fi
cd "$SCRIPT_DIR"

# Stop services we started
cleanup_services

if [ "$TEST_PASSED" = "false" ]; then
    echo ""
    echo "❌ Integration tests failed — aborting deployment."
    exit 1
fi

echo ""
echo "✅ Integration tests passed!"
echo ""

# ---------------------------------------------------------------------------
# Deploy
# ---------------------------------------------------------------------------

# Sync code to server (excluding unnecessary files)
echo "📦 Syncing code..."
rsync -avz --progress \
    --exclude '.git' \
    --exclude 'node_modules' \
    --exclude 'bin' \
    --exclude 'venv' \
    --exclude '__pycache__' \
    --exclude '.env' \
    --exclude '.env.prod' \
    --exclude 'dist' \
    --exclude '*.log' \
    ./ ${SERVER_USER}@${SERVER_IP}:${APP_DIR}/

# Build and restart on server
echo "🔨 Building and starting services..."
ssh ${SERVER_USER}@${SERVER_IP} << 'ENDSSH'
cd /opt/tradingsandbox

# Check if .env.prod exists
if [ ! -f .env.prod ]; then
    echo "⚠️  .env.prod not found! Copy from .env.prod.example and configure."
    exit 1
fi

# Build and restart
docker-compose -f docker-compose.prod.yml build
docker-compose -f docker-compose.prod.yml up -d

# Show status
echo ""
echo "✅ Deployment complete!"
docker-compose -f docker-compose.prod.yml ps
ENDSSH

echo ""
echo "🌐 Your app is running at:"
echo "   Frontend: http://${SERVER_IP}"
echo "   API:      http://${SERVER_IP}:8080"
echo "   Data API: http://${SERVER_IP}:8000"
