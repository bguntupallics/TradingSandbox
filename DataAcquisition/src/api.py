import threading

from fastapi import FastAPI, APIRouter, Depends
from slowapi import Limiter, _rate_limit_exceeded_handler
from slowapi.util import get_remote_address
from slowapi.errors import RateLimitExceeded
from starlette.requests import Request

from src.auth import verify_api_key
from src import services
from src.routes import prices, search, splits

# ─── Rate limiting ───────────────────────────────────────────────────────────
limiter = Limiter(key_func=get_remote_address)

# ─── App ─────────────────────────────────────────────────────────────────────
app = FastAPI(
    title="Data Acquisition API for TradingSandbox",
    description="API for fetching stock data from Alpaca",
    version="1.0.0",
)

app.state.limiter = limiter
app.add_exception_handler(RateLimitExceeded, _rate_limit_exceeded_handler)


# ─── Health check (no auth required) ────────────────────────────────────────
@app.get("/health", include_in_schema=False)
def health_check():
    """Health check endpoint for service orchestration (no auth required)"""
    return {"status": "ok"}


# ─── Protected router (API key required) ────────────────────────────────────
api_router = APIRouter(dependencies=[Depends(verify_api_key)])


@api_router.get("/")
@limiter.limit("30/minute")
def root(request: Request):
    return {
        "message": "Welcome to TradingSandbox Data Acquisition, Powered by Alpaca Markets :)"
    }


api_router.include_router(prices.router)
api_router.include_router(search.router)
api_router.include_router(splits.router)

app.include_router(api_router)


# ─── Eagerly load asset cache on startup ────────────────────────────────────
@app.on_event("startup")
def _warm_asset_cache():
    """Load the asset list in a background thread so startup isn't blocked."""
    threading.Thread(target=services.get_assets, daemon=True).start()
