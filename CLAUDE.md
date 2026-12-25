# CLAUDE.md — Project Context for Claude Code

## Project Overview
TradingSandbox is a paper trading platform. Users start with $100k virtual cash and trade real stocks with live market data.

## Architecture

| Component | Tech | Port | Dir |
|-----------|------|------|-----|
| API | Go 1.26, chi router, pgx | 8080 | `TradingSandbox-Go-API/` |
| Frontend | React 19, TypeScript, Vite, Recharts | 5173 | `TradingSandbox-FrontEnd/` |
| Data Acquisition | Python 3.12, FastAPI, Alpaca API, yfinance | 8000 | `DataAcquisition/` |
| Database | PostgreSQL 15 (Docker) | 5432 | — |
| Infrastructure | AWS EC2 + Docker Compose, Terraform (`environments/minimal`) | — | `infrastructure/` |

## Running Locally
```bash
./builder run-all    # starts DB, API, DataAcquisition, Frontend concurrently
./builder stop       # stops all
make test            # runs all test suites
```
Individual: `make run-api`, `make run-frontend`, `make run-data`

## Key Patterns

### Go API (`TradingSandbox-Go-API/`)
- **Entry:** `main.go` — wires repos → services → handlers
- **Layout:** `handler/` (HTTP) → `service/` (business logic) → `repo/` (SQL) → `model/` (structs)
- **DTOs:** `dto/` for request/response types, separate from `model/`
- **Auth:** JWT cookies, middleware in `middleware/jwt.go`
- **Account recovery:** no email is ever sent. Users recover with Google sign-in or one-time recovery codes (`service/credentials.go`). Linking Google removes the password, codes and sessions, because emails are never verified
- **Order sizing:** orders are for shares or a dollar amount (`service/order_size.go`). Shares have 6 decimals; rounding must never favor the trader. Queued dollar orders keep `quantity` 0 until filled
- **Schema changes:** existing tables are altered in `db/migrate.go`, run at startup; there are no migration files
- **WebSocket:** `ws/` hub for live price streaming
- **Scheduler:** `scheduler/scheduler.go` — cron jobs (snapshots at 4:30 PM ET Mon-Fri, pending order processing, stock split checks)
- **Config:** `.env` file loaded by `config/config.go`
- **Build:** `go build -o bin/api .` or just `go run .`
- **Test:** `go test ./...`

### Frontend (`TradingSandbox-FrontEnd/`)
- **Entry:** `src/main.tsx` → React Router
- **Pages:** `src/pages/` — Dashboard.tsx (portfolio), StockDetailPage.tsx (individual stock)
- **Components:** `src/components/` — UnifiedChart.tsx (shared chart for both pages)
- **Services:** `src/services/api.ts` (REST), `src/services/websocket.ts` (live prices)
- **Hooks:** `src/hooks/useLivePrice.ts` — WebSocket price subscriptions
- **Styles:** `src/styles/global.css` — single CSS file, CSS variables for theming
- **Utils:** `src/utils/chartUtils.ts` — shared chart helpers (market time, tick picking)
- **Auth:** cookie-based, `credentials: 'include'` on all fetches
- **Build:** `npx tsc -b` (type check — plain `tsc --noEmit` checks nothing here because of project references), `npm run build` (production)
- **Test:** `npx vitest run`, lint with `npm run lint`

### Data Acquisition (`DataAcquisition/`)
- **Entry:** `src/api.py` — FastAPI app, wires the routers
- **Layout:** `src/routes/` (prices, search, splits), `src/services.py` (HTTP/Alpaca/yfinance clients, caches), `src/models.py`, `src/auth.py`, `src/config.py`
- **Endpoints:** market bars, latest trades, company info, market status, stock splits
- **Data sources:** Alpaca (bars, trades, market status), yfinance (company info, splits)
- **Auth:** API key via SHA256 hash
- **Run:** `uvicorn src.api:app --reload --host 0.0.0.0 --port 8000`

## Database (PostgreSQL)
- Docker container: `tradingsandbox-postgres`
- Connect: `docker exec tradingsandbox-postgres psql -U postgres -d tradingsandbox`
- Key tables: `users`, `holdings`, `trades`, `portfolio_snapshots`, `pending_orders`, `watchlist_items`, `notifications`
- Snapshots: daily portfolio value, seeded with 5 years of $100k flat history on registration

## Chart System (recently refactored)
- **UnifiedChart** (`src/components/UnifiedChart.tsx`): single AreaChart component used by both Dashboard and StockDetailPage
- **Props-driven:** parent pages compute `data`, `xAxisConfig`, `yAxisConfig`, `tooltipConfig` and pass them in
- **Period selector:** rendered inside UnifiedChart at bottom-center
- **chartUtils.ts:** `toETMinutes`, `formatMarketTime`, `pickCategoryTicks`, market constants
- **Intraday (1D):** numeric x-axis with market time ticks (570-960 minutes)
- **Weekly (1W):** numeric index x-axis with tick at first point of each trading day
- **Other periods:** category x-axis with ~6 evenly-spaced ticks via `pickCategoryTicks`, always including today
- **Half days and holidays:** never assume a 4 PM close; use `PriceService.MarketHours` (API) or `useMarketClose` / `StockDay.hours` (frontend)
- **After hours:** stock pages measure changes to the official close and show later trades separately (`splitAfterHours`). Portfolios do the same through `/api/trade/portfolio/close`; daily snapshots are valued at official closes
- **ALL:** portfolio starts the day before the first trade; stocks start at the first trading day (Yahoo, `/full-history`)
- **Colors:** green (#4caf50) for positive, red (#f44336) for negative, gradient fill

## Deployment

- **Domain:** https://bhargavguntupalli.com
- **Host:** AWS EC2 instance, all services run as Docker containers via `docker-compose.prod.yml`
- **CI/CD:** GitHub Actions (`.github/workflows/deploy.yml`) — every push to `main` runs all unit tests, builds images on GitHub (ghcr.io, tagged by folder contents), then `infrastructure/deploy.sh` on EC2 switches to them and rolls back if a service is unhealthy
- **Rollbacks don't undo database changes:** `db/migrate.go` must only make changes the previous version can live with
- **Integration tests** need Alpaca keys, so they don't run on GitHub. Run `make test-integration` before pushing API changes
- **Secrets:** fetched from AWS SSM Parameter Store (`/tradingsandbox/prod/`) via `infrastructure/fetch-secrets.sh` → `.env.prod`
- **Logs:** CloudWatch via `docker-compose.cloudwatch.yml` (awslogs driver)
  - Log groups: `/tradingsandbox/api`, `/tradingsandbox/data-acq`, `/tradingsandbox/db`, `/tradingsandbox/frontend`
  - Region: `us-west-2`
- **Production compose:** `docker-compose -f docker-compose.prod.yml -f docker-compose.cloudwatch.yml up -d`
- **Frontend:** served via Nginx on port 80 (container port 3000 → 80), Vite builds at image build time; the API address is set in its Dockerfile
- **Internal networking:** API (8080), DataAcquisition (8000), PostgreSQL (5432) all bound to 127.0.0.1 — only frontend is public-facing
- **Host config:** nginx (`infrastructure/nginx/`) and cron jobs (`infrastructure/cron/`) are installed on every deploy by `infrastructure/setup-host.sh`. Never edit them on the server. See `infrastructure/README.md`
- **Tracking deploys:** `gh run list` to check GitHub Actions status

## Portfolio History
- **Cron snapshot:** `scheduler.go` runs at 4:30 PM ET Mon-Fri, calls `SnapshotAllUsersWithHoldings`, then `FillMissingDays` (replays the user's trades at closing prices for days with no snapshot; never overwrites)
- **Portfolio value** = cash + cash reserved for queued buys + holdings
- **Registration/Reset seed:** `seedFlatHistory` in `service/user.go` bulk-inserts 5 years of daily $100k snapshots via `generate_series`
- **Gap filling:** `GetHistory` in `service/snapshot.go` carries forward last known value for missing days
- **Intraday (1D/1W):** `RecordIntradayValues` stores each user's value in `portfolio_value_points` every minute while the market is open (kept 10 days); `GetIntradayHistory` reads them back, falling back to daily snapshots. Only the latest point is computed live — never reprice current holdings at past prices
- **API endpoint:** `GET /api/trade/portfolio/history?days=N` (1=intraday, 7=weekly, 30/90/180/365/1825=daily snapshots)
