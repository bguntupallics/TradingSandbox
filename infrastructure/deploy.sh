#!/bin/bash
set -e

# TradingSandbox deployment script
# Usage: ssh into EC2, then run this script

APP_DIR="/opt/tradingsandbox"
REPO_URL="https://github.com/bhargavguntupalli/TradingSandbox.git"

echo "=== TradingSandbox Deploy ==="

# Check if repo exists, clone or pull
if [ -d "$APP_DIR/.git" ]; then
    echo "Pulling latest changes..."
    cd "$APP_DIR"
    git pull origin main
else
    echo "Cloning repository..."
    git clone "$REPO_URL" "$APP_DIR"
    cd "$APP_DIR"
fi

# Check for .env file
if [ ! -f "$APP_DIR/.env.prod" ]; then
    echo ""
    echo "ERROR: .env.prod not found!"
    echo "Create $APP_DIR/.env.prod with the following variables:"
    echo ""
    echo "  POSTGRES_USER=tradingsandbox"
    echo "  POSTGRES_PASSWORD=<strong-password>"
    echo "  JWT_SECRET=<random-secret>"
    echo "  ADMIN_USERNAME=admin"
    echo "  ADMIN_PASSWORD=<admin-password>"
    echo "  ADMIN_FIRST_NAME=Admin"
    echo "  ADMIN_LAST_NAME=User"
    echo "  ADMIN_EMAIL=admin@tradingsandbox.com"
    echo "  FASTAPI_ACCESS_KEY=<random-key>"
    echo "  ALPACA_API_KEY=<your-alpaca-key>"
    echo "  ALPACA_API_SECRET=<your-alpaca-secret>"
    echo "  GOOGLE_CLIENT_ID=<your-google-client-id>"
    echo "  GOOGLE_CLIENT_SECRET=<your-google-client-secret>"
    echo "  APP_FRONTEND_URL=http://your-domain.com"
    echo "  APP_BACKEND_URL=http://your-domain.com:8080"
    echo "  APP_COOKIE_DOMAIN=your-domain.com"
    echo "  VITE_API_BASE_URL=http://your-domain.com:8080"
    echo ""
    exit 1
fi

# Build and deploy
echo "Building and starting services..."
docker-compose -f docker-compose.prod.yml --env-file .env.prod down --remove-orphans 2>/dev/null || true
docker-compose -f docker-compose.prod.yml --env-file .env.prod up -d --build

echo ""
echo "Waiting for services to start..."
sleep 10

# Check service health
echo ""
echo "=== Service Status ==="
docker-compose -f docker-compose.prod.yml ps

echo ""
echo "Deploy complete! Check logs with: docker-compose -f docker-compose.prod.yml logs -f"
