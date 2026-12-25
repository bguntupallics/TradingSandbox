# TradingSandbox

A Robinhood-style paper trading platform where you trade with fake money at real market prices. Built with React, Go, Python FastAPI, and PostgreSQL.

## Features

- **Paper trading** with $100,000 starting balance at live market prices
- **Queued orders** when market is closed, auto-executed at next open
- **Orders in shares or dollars**, with fractional shares to 6 decimals ($1 minimum for dollar orders)
- **Stock detail pages** with price charts (1D, 1W, 1M, 3M, 6M, 1Y), company info, and key stats
- **Portfolio history chart** tracking value over time
- **Watchlist** to track stocks you're interested in
- **In-app notifications** for trades, queued orders, account events
- **Google OAuth2** sign-in/sign-up
- **Account recovery** with Google sign-in or one-time recovery codes, and **account reset** (back to $100k)
- **Dark/light mode**

## Prerequisites

- Go 1.26+
- Node.js 24+
- Python 3.12+
- Docker Desktop (for PostgreSQL)
- [Alpaca Markets](https://alpaca.markets/) account (free paper trading API keys)

## Quick Start

```bash
# 1. First-time setup — checks prerequisites, creates .env files
./builder setup

# 2. Add your Alpaca API keys to DataAcquisition/.env

# 3. Start everything (database + all 3 services)
./builder run-all
```

Services will be available at:
- **Frontend:** http://localhost:5173
- **API:** http://localhost:8080
- **Data Service:** http://localhost:8000

## Builder Commands

```bash
# Setup & Database
./builder setup            # Check prerequisites, create .env files
./builder db-start         # Start PostgreSQL via Docker
./builder db-stop          # Stop PostgreSQL container
./builder db-reset         # Delete all database data (destructive!)

# Build
./builder build            # Build all services
./builder build-api        # Build API only
./builder build-frontend   # Build Frontend only
./builder build-data       # Setup DataAcquisition venv + deps

# Run
./builder run-all          # Start DB + all services concurrently
./builder run-api          # Run API service
./builder run-frontend     # Run Frontend dev server
./builder run-data         # Run DataAcquisition service

# Test
./builder test             # Run all tests
./builder test-api         # API tests
./builder test-frontend    # Frontend tests + lint
./builder test-data        # Python tests
./builder test-integration # Integration tests (auto-starts services)

# Other
./builder clean            # Clean all build artifacts
./builder config           # Show current configuration
./builder status           # Show running services
./builder stop             # Stop all services
```

All commands are also available via `make` (e.g., `make run-all`, `make db-start`).

## Configuration

### Environment Files

| File | Purpose |
|------|---------|
| `TradingSandbox-Go-API/.env` | Database URL, JWT secret, FastAPI access key |
| `DataAcquisition/.env` | Alpaca API keys, access key hash |
| `TradingSandbox-FrontEnd/.env` | API base URL |

Run `./builder setup` to generate these with defaults. You only need to add your Alpaca keys to `DataAcquisition/.env`.

### Build Config

[bb.config](bb.config) controls service ports and build options.

## Project Structure

- **TradingSandbox-Go-API/** — Go REST API (chi router, sqlx, JWT auth, OAuth2, trading engine)
- **TradingSandbox-FrontEnd/** — React/TypeScript frontend (Vite, Recharts, Lucide icons)
- **DataAcquisition/** — Python FastAPI service (Alpaca market data, yfinance company info)
- **infrastructure/** — Terraform (AWS EC2), health watchdog, CloudWatch logging

## Deployment

Pushes to `main` auto-deploy to EC2 via GitHub Actions. The deploy:
1. Builds Docker images first (old containers keep running until build succeeds)
2. Swaps to new containers with `docker-compose up -d`
3. Installs a health watchdog cron that auto-restarts unhealthy containers

See [infrastructure/README.md](infrastructure/README.md) for how deploys work and how to undo one.
