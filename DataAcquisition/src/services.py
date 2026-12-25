import logging
import threading
import time as _time
from datetime import datetime, timedelta

import requests
import yfinance as yf
from requests.adapters import HTTPAdapter
from urllib3.util.retry import Retry
from alpaca.data.historical import StockHistoricalDataClient
from cachetools import TTLCache
from concurrent.futures import ThreadPoolExecutor

from src.config import KEY, SECRET, ALPACA_TRADING_BASE_URL, ALPACA_HEADERS

logger = logging.getLogger(__name__)

# ─── HTTP session with retry logic ──────────────────────────────────────────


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

# ─── Alpaca client ───────────────────────────────────────────────────────────

client = StockHistoricalDataClient(api_key=KEY, secret_key=SECRET)

# ─── Caches ──────────────────────────────────────────────────────────────────

latest_trade_cache = TTLCache(maxsize=200, ttl=5)
market_status_cache = TTLCache(maxsize=1, ttl=30)
company_info_cache = TTLCache(maxsize=200, ttl=3600)
calendar_cache = TTLCache(maxsize=50, ttl=6 * 3600)
full_history_cache = TTLCache(maxsize=100, ttl=6 * 3600)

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


def get_assets() -> list[dict]:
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


# ─── Thread pool for yfinance timeout ────────────────────────────────────────

yf_executor = ThreadPoolExecutor(max_workers=8)


def fetch_yf_info(symbol: str) -> dict:
    """Fetch yfinance info in a thread with timeout."""
    ticker = yf.Ticker(symbol)
    return ticker.info


def fetch_full_history(symbol: str, max_points: int = 500) -> list[dict]:
    """Daily closes since the first trading day, adjusted for splits, oldest first.

    Evenly thinned to about max_points, always keeping the first and last day.
    """
    closes = yf.Ticker(symbol).history(period="max", interval="1d", auto_adjust=False)
    if closes.empty:
        return []
    closes = closes["Close"].dropna()
    last = len(closes) - 1
    count = min(len(closes), max_points)
    picked = sorted({round(i * last / max(count - 1, 1)) for i in range(count)})
    return [
        {"timestamp": closes.index[i].isoformat(), "close": float(closes.iloc[i])}
        for i in picked
    ]


def fetch_splits(symbol: str, cutoff_date: datetime) -> tuple[str, list[dict]]:
    """Fetch splits for a symbol from yfinance, returning only those after cutoff_date."""
    try:
        ticker = yf.Ticker(symbol)
        splits = ticker.splits
        if splits is None or splits.empty:
            return symbol, []
        results = []
        for dt, ratio in splits.items():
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
