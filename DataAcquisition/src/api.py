from fastapi import FastAPI, APIRouter, HTTPException, Depends, Security, status
from fastapi.security.api_key import APIKeyHeader
from datetime import datetime, timezone, timedelta
from typing import Optional, List
from pydantic import BaseModel, Field, ConfigDict
import requests
from requests.adapters import HTTPAdapter
from urllib3.util.retry import Retry
import yfinance as yf
from alpaca.data.historical import StockHistoricalDataClient
from alpaca.data.requests import StockBarsRequest
from alpaca.data.timeframe import TimeFrame
from alpaca.data.enums import Adjustment, DataFeed
import os
import re
import logging
import hashlib
import hmac
import threading
import time as _time
from dotenv import load_dotenv
from slowapi import Limiter, _rate_limit_exceeded_handler
from slowapi.util import get_remote_address
from slowapi.errors import RateLimitExceeded
from starlette.requests import Request
from cachetools import TTLCache
from concurrent.futures import ThreadPoolExecutor, TimeoutError as FuturesTimeoutError

# ─── yfinance cache ──────────────────────────────────────────────────────────
yf.set_tz_cache_location("/tmp/yfinance_cache")

# setting up the logger
logger = logging.getLogger(__name__)

# ─── Symbol validation ───────────────────────────────────────────────────────
SYMBOL_PATTERN = re.compile(r'^[A-Z]{1,5}$')


def validate_symbol(symbol: str) -> str:
    s = symbol.upper().strip()
    if not SYMBOL_PATTERN.match(s):
        raise HTTPException(status_code=400, detail=f"Invalid stock symbol: {symbol}")
    return s

# ─── Environment ────────────────────────────────────────────────────────────
load_dotenv()  # <-- this reads .env into os.environ

# reading env variables from .env files
KEY = os.getenv("ALPACA_API_KEY")
SECRET = os.getenv("ALPACA_API_SECRET")
ACCESS_KEY_HASH = os.getenv("ACCESS_KEY_HASH")

# error handling if alpaca keys are not in the .env file
if not KEY or not SECRET or not ACCESS_KEY_HASH:
    raise RuntimeError("ALPACA_API_KEY, ALPACA_API_SECRET and ACCESS_KEY_HASH must be set in .env")

# Paper trading keys start with "PK", live keys start with "AK"
ALPACA_TRADING_BASE_URL = (
    "https://paper-api.alpaca.markets" if KEY.startswith("PK")
    else "https://api.alpaca.markets"
)

# ─── Shared Alpaca API headers ──────────────────────────────────────────────
ALPACA_HEADERS = {
    "accept": "application/json",
    "APCA-API-KEY-ID": KEY,
    "APCA-API-SECRET-KEY": SECRET,
}

# ─── API-key security setup ──────────────────────────────────────────────────────
API_KEY_NAME = "X-ACCESS-KEY"
api_key_header = APIKeyHeader(name=API_KEY_NAME, auto_error=False)


def verify_api_key(request: Request = None, provided_key: str = Security(api_key_header)):
    client_ip = request.client.host if request else "unknown"
    if not provided_key:
        logger.warning("Missing API key from %s", client_ip)
        raise HTTPException(status_code=status.HTTP_403_FORBIDDEN, detail="Missing API key")

    # compute SHA256 hex of what the client gave us
    provided_hash = hashlib.sha256(provided_key.encode()).hexdigest()

    # constant-time compare
    if hmac.compare_digest(provided_hash, ACCESS_KEY_HASH):
        return provided_key

    logger.warning("Invalid API key from %s", client_ip)
    raise HTTPException(status_code=status.HTTP_403_FORBIDDEN, detail="Invalid API key")


# ─── Rate limiting ───────────────────────────────────────────────────────────────
limiter = Limiter(key_func=get_remote_address)

# ─── App instantiation ───────────────────────────────────────────────────────────
app = FastAPI(
    title="Data Acquisition API for TradingSandbox",
    description="API for fetching stock data from Alpaca",
    version="1.0.0",
)

app.state.limiter = limiter
app.add_exception_handler(RateLimitExceeded, _rate_limit_exceeded_handler)

# ─── Health check (no auth required) ─────────────────────────────────────────────
@app.get("/health", include_in_schema=False)
def health_check():
    """Health check endpoint for service orchestration (no auth required)"""
    return {"status": "ok"}

# ─── Protected router (API key required) ─────────────────────────────────────────
api_router = APIRouter(dependencies=[Depends(verify_api_key)])

# Initialize Alpaca client for historical bars
client = StockHistoricalDataClient(api_key=KEY, secret_key=SECRET)

# Create a requests session with retry logic for transient SSL errors
def create_retry_session(retries=3, backoff_factor=0.5):
    session = requests.Session()
    retry = Retry(
        total=retries,
        read=retries,
        connect=retries,
        backoff_factor=backoff_factor,
        status_forcelist=(500, 502, 503, 504),
        allowed_methods=["GET"],
    )
    adapter = HTTPAdapter(max_retries=retry)
    session.mount("https://", adapter)
    session.mount("http://", adapter)
    return session

http_session = create_retry_session()

# ─── Caches ─────────────────────────────────────────────────────────────────────
latest_trade_cache = TTLCache(maxsize=200, ttl=5)       # 5-second TTL for latest trades
market_status_cache = TTLCache(maxsize=1, ttl=30)       # 30-second TTL for market status
company_info_cache = TTLCache(maxsize=200, ttl=3600)    # 1-hour TTL for company info

# ─── Asset list cache (loaded once, refreshed hourly) ────────────────────────
_asset_cache_lock = threading.Lock()
_cached_assets: list[dict] = []
_asset_cache_time: float = 0
_ASSET_CACHE_TTL = 3600  # 1 hour


def _load_asset_list() -> list[dict]:
    """Fetch all active US equity assets from Alpaca and filter to tradable only."""
    url = f"{ALPACA_TRADING_BASE_URL}/v2/assets"
    params = {"status": "active", "asset_class": "us_equity"}
    resp = http_session.get(url, headers=ALPACA_HEADERS, params=params, timeout=15)
    if resp.status_code != 200:
        logger.error("Failed to load asset list: HTTP %d", resp.status_code)
        return []
    assets = resp.json()
    # Pre-filter to tradable and pre-uppercase names for fast searching
    return [
        {
            "symbol": a["symbol"],
            "name": a.get("name", ""),
            "name_upper": a.get("name", "").upper(),
            "exchange": a.get("exchange", ""),
        }
        for a in assets
        if a.get("tradable", False)
    ]


def _get_assets() -> list[dict]:
    """Return cached asset list, refreshing if stale."""
    global _cached_assets, _asset_cache_time
    now = _time.monotonic()
    if _cached_assets and (now - _asset_cache_time) < _ASSET_CACHE_TTL:
        return _cached_assets
    with _asset_cache_lock:
        # Double-check after acquiring lock
        if _cached_assets and (_time.monotonic() - _asset_cache_time) < _ASSET_CACHE_TTL:
            return _cached_assets
        logger.info("Loading asset list from Alpaca...")
        new_assets = _load_asset_list()
        if new_assets:
            _cached_assets = new_assets
            _asset_cache_time = _time.monotonic()
            logger.info("Loaded %d tradable assets", len(_cached_assets))
        return _cached_assets

# ─── Thread pool for yfinance timeout ───────────────────────────────────────────
yf_executor = ThreadPoolExecutor(max_workers=8)


# ─── Models ────────────────────────────────────────────────────────────────────
class SimplifiedTrade(BaseModel):
    price: float = Field(..., alias="p")
    timestamp: datetime = Field(..., alias="t")
    volume: int = Field(..., alias="s")

    model_config = ConfigDict(
        populate_by_name=True,
        # alias population is on by default in V2
    )


class BarData(BaseModel):
    symbol: str
    start_date: datetime
    end_date: datetime
    timeframe: str = "1Hour"
    bars: dict


class MarketCapResponse(BaseModel):
    symbol: str
    market_cap: float
    currency: str
    timestamp: datetime


class MarketStatus(BaseModel):
    is_open: bool  # true if market is open now
    next_open: datetime  # when the market will next open
    next_close: datetime  # when the market will next close


class StockSuggestion(BaseModel):
    symbol: str
    name: str
    exchange: str


class StockSearchResult(BaseModel):
    suggestions: list[StockSuggestion]


# ─── Endpoints ─────────────────────────────────────────────────────────────────
@api_router.get("/")
@limiter.limit("30/minute")
def root(request: Request):
    return {
        "message": "Welcome to TradingSandbox Data Acquisition, Powered by Alpaca Markets :)"
    }


@api_router.get("/latest-trade/{symbol}", response_model=SimplifiedTrade, response_model_by_alias=False)
@limiter.limit("30/minute")
def get_latest_trade(symbol: str, request: Request):
    """Get the latest trade data for a specific stock symbol"""
    symbol = validate_symbol(symbol)
    cache_key = symbol
    if cache_key in latest_trade_cache:
        return latest_trade_cache[cache_key]

    url = f"https://data.alpaca.markets/v2/stocks/{symbol}/trades/latest?feed=iex&currency=USD"

    try:
        response = http_session.get(url, headers=ALPACA_HEADERS, timeout=10)
        if response.status_code != 200:
            raise HTTPException(
                status_code=response.status_code,
                detail="Failed to fetch data from Alpaca"
            )

        data = response.json()
        trade_obj = data["trade"]
        latest_trade_cache[cache_key] = trade_obj
        return trade_obj
    except requests.exceptions.RequestException as e:
        logger.exception("Error fetching latest trade for %s: %s", symbol, str(e))
        raise HTTPException(
            status_code=503,
            detail="Alpaca API temporarily unavailable"
        )


@api_router.get("/bars/{symbol}", response_model=BarData)
@limiter.limit("20/minute")
def get_stock_bars(
        symbol: str,
        start_date: str,
        end_date: str,
        request: Request,
        timeframe: Optional[str] = "1Day"
):
    """Get historical bar data for a specific stock symbol

    - timeframe options: 1Min, 5Min, 15Min, 1Hour, 1Day, 1Week, 1Month
    - date format: YYYY-MM-DD
    """
    symbol = validate_symbol(symbol)
    # Map string timeframe to TimeFrame enum
    timeframe_map = {
        "1Min": TimeFrame.Minute,
        "5Min": TimeFrame.Minute,
        "15Min": TimeFrame.Minute,
        "1Hour": TimeFrame.Hour,
        "1Day": TimeFrame.Day,
        "1Week": TimeFrame.Week,
        "1Month": TimeFrame.Month
    }

    # Parse dates
    try:
        start = datetime.fromisoformat(start_date)
        end = datetime.fromisoformat(end_date)
    except ValueError:
        raise HTTPException(
            status_code=400,
            detail="Invalid date format. Use YYYY-MM-DD"
        )

    if timeframe not in timeframe_map:
        raise HTTPException(
            status_code=400,
            detail=f"Invalid timeframe. Options: {', '.join(timeframe_map.keys())}"
        )

    tf = timeframe_map[timeframe]
    multiplier = 1
    if timeframe == "5Min":
        multiplier = 5
    elif timeframe == "15Min":
        multiplier = 15

    bar_request = StockBarsRequest(
        symbol_or_symbols=symbol,
        timeframe=tf,
        multiplier=multiplier if timeframe in ["5Min", "15Min"] else None,
        start=start,
        end=end,
        feed=DataFeed.IEX,
        adjustment=Adjustment.SPLIT,
    )

    try:
        bars = client.get_stock_bars(bar_request)
        return {
            "symbol": symbol,
            "start_date": start,
            "end_date": end,
            "timeframe": timeframe,
            "bars": bars.data
        }
    except Exception as e:
        logger.exception("Error fetching bars for %s", symbol)
        raise HTTPException(
            status_code=500,
            detail="An internal error occurred while fetching bar data."
        )


def _fetch_yf_info(symbol: str) -> dict:
    """Fetch yfinance info in a thread with timeout."""
    ticker = yf.Ticker(symbol)
    return ticker.info


@api_router.get("/market-cap/{symbol}", response_model=MarketCapResponse)
@limiter.limit("20/minute")
def get_market_cap(symbol: str, request: Request):
    symbol = validate_symbol(symbol)

    try:
        future = yf_executor.submit(_fetch_yf_info, symbol)
        info = future.result(timeout=10)
    except FuturesTimeoutError:
        raise HTTPException(status_code=504, detail=f"Timeout fetching data for {symbol}")
    except Exception as e:
        logger.exception("Error fetching market cap for %s: %s", symbol, str(e))
        raise HTTPException(status_code=503, detail=f"Failed to fetch data for {symbol}")

    market_cap = info.get("marketCap")
    currency = info.get("currency", "USD")
    price = info.get("regularMarketPrice") or info.get("previousClose")

    if market_cap is None or price is None:
        raise HTTPException(
            status_code=404,
            detail=f"Data not available for {symbol}"
        )

    # 2. Return structured response
    return MarketCapResponse(symbol=symbol, market_cap=market_cap, currency=currency, timestamp=datetime.now(timezone.utc))


@api_router.get("/market-status", response_model=MarketStatus)
@limiter.limit("30/minute")
def get_market_status(request: Request):
    """Return current market open status and upcoming open/close times."""
    cache_key = "market_status"
    if cache_key in market_status_cache:
        return market_status_cache[cache_key]

    url = f"{ALPACA_TRADING_BASE_URL}/v2/clock"

    try:
        resp = http_session.get(url, headers=ALPACA_HEADERS, timeout=10)
        if resp.status_code != 200:
            raise HTTPException(status_code=resp.status_code, detail="Failed to fetch market clock from Alpaca")
        result = resp.json()
        market_status_cache[cache_key] = result
        return result
    except requests.exceptions.RequestException as e:
        logger.exception("Error fetching market status: %s", str(e))
        raise HTTPException(
            status_code=503,
            detail="Alpaca API temporarily unavailable"
        )


@api_router.get("/search/{query}", response_model=StockSearchResult)
@limiter.limit("60/minute")
def search_stocks(query: str, request: Request, limit: int = 10):
    """Search for stocks by symbol or name.

    Returns matching tradable US stocks from the cached asset list.
    """
    if not query:
        return {"suggestions": []}

    limit = min(limit, 25)
    query = query.upper().strip()

    try:
        assets = _get_assets()

        # Filter assets that match the query (symbol starts with or name contains)
        suggestions = []
        for asset in assets:
            if asset["symbol"].startswith(query) or query in asset["name_upper"]:
                suggestions.append({
                    "symbol": asset["symbol"],
                    "name": asset["name"],
                    "exchange": asset["exchange"],
                })

        # Sort by best match (exact symbol match first, then by symbol length)
        suggestions.sort(key=lambda x: (
            0 if x["symbol"] == query else 1,  # Exact match first
            0 if x["symbol"].startswith(query) else 1,  # Prefix match second
            len(x["symbol"])  # Shorter symbols first
        ))

        return {"suggestions": suggestions[:limit]}

    except Exception as e:
        logger.exception("Error searching stocks: %s", str(e))
        raise HTTPException(
            status_code=503,
            detail="Stock search temporarily unavailable"
        )


@api_router.get("/validate/{symbol}")
@limiter.limit("60/minute")
def validate_stock_symbol(symbol: str, request: Request):
    """Validate if a stock symbol exists and is tradable.

    Uses the cached asset list for instant lookups.
    Returns symbol info if valid, 404 if not found.
    """
    symbol = validate_symbol(symbol)

    # Check the cached asset list first (instant)
    assets = _get_assets()
    for asset in assets:
        if asset["symbol"] == symbol:
            return {
                "valid": True,
                "symbol": asset["symbol"],
                "name": asset["name"],
                "exchange": asset["exchange"],
                "tradable": True,
            }

    raise HTTPException(
        status_code=404,
        detail=f"Stock symbol '{symbol}' not found. Please check the ticker and try again."
    )


class CompanyInfo(BaseModel):
    symbol: str
    name: Optional[str] = None
    sector: Optional[str] = None
    industry: Optional[str] = None
    description: Optional[str] = None
    market_cap: Optional[float] = None
    pe_ratio: Optional[float] = None
    eps: Optional[float] = None
    dividend_yield: Optional[float] = None
    high_52w: Optional[float] = None
    low_52w: Optional[float] = None
    avg_volume: Optional[int] = None
    beta: Optional[float] = None


@api_router.get("/company-info/{symbol}", response_model=CompanyInfo)
@limiter.limit("20/minute")
def get_company_info(symbol: str, request: Request):
    """Get company info and key statistics for a stock symbol."""
    symbol = validate_symbol(symbol)

    if symbol in company_info_cache:
        return company_info_cache[symbol]

    try:
        future = yf_executor.submit(_fetch_yf_info, symbol)
        info = future.result(timeout=10)
    except FuturesTimeoutError:
        raise HTTPException(status_code=504, detail=f"Timeout fetching data for {symbol}")
    except Exception as e:
        logger.exception("Error fetching company info for %s: %s", symbol, str(e))
        raise HTTPException(status_code=503, detail=f"Failed to fetch data for {symbol}")

    if not info or not info.get("shortName"):
        raise HTTPException(status_code=404, detail=f"Company info not available for {symbol}")

    result = CompanyInfo(
        symbol=symbol,
        name=info.get("shortName") or info.get("longName"),
        sector=info.get("sector"),
        industry=info.get("industry"),
        description=info.get("longBusinessSummary"),
        market_cap=info.get("marketCap"),
        pe_ratio=info.get("trailingPE"),
        eps=info.get("trailingEps"),
        dividend_yield=info.get("dividendYield"),
        high_52w=info.get("fiftyTwoWeekHigh"),
        low_52w=info.get("fiftyTwoWeekLow"),
        avg_volume=info.get("averageVolume"),
        beta=info.get("beta"),
    )
    company_info_cache[symbol] = result
    return result


# ─── Stock Splits ─────────────────────────────────────────────────────────────

def _fetch_splits(symbol: str, cutoff_date: datetime) -> tuple[str, list[dict]]:
    """Fetch splits for a symbol from yfinance, returning only those after cutoff_date."""
    try:
        ticker = yf.Ticker(symbol)
        splits = ticker.splits  # pandas Series: DatetimeIndex → float ratio
        if splits is None or splits.empty:
            return symbol, []
        results = []
        for dt, ratio in splits.items():
            # dt is a pandas Timestamp (tz-aware or naive)
            split_date = dt.to_pydatetime().replace(tzinfo=None)
            if split_date >= cutoff_date:
                results.append({
                    "date": split_date.strftime("%Y-%m-%d"),
                    "ratio": float(ratio),
                })
        return symbol, results
    except Exception as e:
        logger.warning("Failed to fetch splits for %s: %s", symbol, e)
        return symbol, []


@api_router.post("/splits/batch")
@limiter.limit("10/minute")
def get_batch_splits(symbols: List[str], request: Request, days: int = 7):
    """Get recent stock splits for a batch of symbols.

    Returns only symbols that had splits within the lookback window.
    """
    if not symbols:
        return {}
    if len(symbols) > 500:
        raise HTTPException(status_code=400, detail="Too many symbols (max 500)")

    cutoff = datetime.now() - timedelta(days=days)
    result = {}

    futures = {
        yf_executor.submit(_fetch_splits, s.upper().strip(), cutoff): s
        for s in symbols
    }
    for future in futures:
        try:
            sym, splits = future.result(timeout=15)
            if splits:
                result[sym] = splits
        except Exception as e:
            logger.warning("Split fetch timed out or failed: %s", e)

    return result


# ─── Include protected router ────────────────────────────────────────────────────
app.include_router(api_router)


# ─── Eagerly load asset cache on startup ────────────────────────────────────────
@app.on_event("startup")
def _warm_asset_cache():
    """Load the asset list in a background thread so startup isn't blocked."""
    threading.Thread(target=_get_assets, daemon=True).start()
