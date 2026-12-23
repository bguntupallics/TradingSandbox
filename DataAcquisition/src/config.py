import os
import re
import logging

import yfinance as yf
from dotenv import load_dotenv
from fastapi import HTTPException

# ─── yfinance cache ──────────────────────────────────────────────────────────
yf.set_tz_cache_location("/tmp/yfinance_cache")

# ─── Logger ──────────────────────────────────────────────────────────────────
logger = logging.getLogger(__name__)

# ─── Symbol validation ───────────────────────────────────────────────────────
SYMBOL_PATTERN = re.compile(r'^[A-Z]{1,5}$')


def validate_symbol(symbol: str) -> str:
    s = symbol.upper().strip()
    if not SYMBOL_PATTERN.match(s):
        raise HTTPException(status_code=400, detail=f"Invalid stock symbol: {symbol}")
    return s


# ─── Environment ─────────────────────────────────────────────────────────────
load_dotenv()

KEY = os.getenv("ALPACA_API_KEY")
SECRET = os.getenv("ALPACA_API_SECRET")
ACCESS_KEY_HASH = os.getenv("ACCESS_KEY_HASH")

if not KEY or not SECRET or not ACCESS_KEY_HASH:
    raise RuntimeError("ALPACA_API_KEY, ALPACA_API_SECRET and ACCESS_KEY_HASH must be set in .env")

# Paper trading keys start with "PK", live keys start with "AK"
ALPACA_TRADING_BASE_URL = (
    "https://paper-api.alpaca.markets" if KEY.startswith("PK")
    else "https://api.alpaca.markets"
)

ALPACA_HEADERS = {
    "accept": "application/json",
    "APCA-API-KEY-ID": KEY,
    "APCA-API-SECRET-KEY": SECRET,
}
