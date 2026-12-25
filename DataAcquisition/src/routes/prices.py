import logging
import re
from concurrent.futures import TimeoutError as FuturesTimeoutError
from datetime import date, datetime, timedelta, timezone
from typing import Literal, Optional

import requests
from fastapi import APIRouter, HTTPException
from alpaca.data.requests import StockBarsRequest
from alpaca.data.timeframe import TimeFrame
from alpaca.data.enums import Adjustment, DataFeed
from slowapi import Limiter
from slowapi.util import get_remote_address
from starlette.requests import Request

from src import services
from src.config import validate_symbol, ALPACA_HEADERS, ALPACA_TRADING_BASE_URL
from src.models import SimplifiedTrade, BarData, MarketStatus

logger = logging.getLogger(__name__)
limiter = Limiter(key_func=get_remote_address)

router = APIRouter()

# Includes share classes such as BRK.B
TICKER_PATTERN = re.compile(r"^[A-Z]{1,5}(\.[A-Z]{1,2})?$")


@router.get("/latest-trade/{symbol}", response_model=SimplifiedTrade, response_model_by_alias=False)
@limiter.limit("120/minute")
def get_latest_trade(symbol: str, request: Request):
    """Get the latest trade data for a specific stock symbol"""
    symbol = validate_symbol(symbol)
    cache_key = symbol
    if cache_key in services.latest_trade_cache:
        return services.latest_trade_cache[cache_key]

    url = f"https://data.alpaca.markets/v2/stocks/{symbol}/trades/latest?feed=iex&currency=USD"

    try:
        response = services.http_session.get(url, headers=ALPACA_HEADERS, timeout=10)
        if response.status_code != 200:
            raise HTTPException(
                status_code=response.status_code,
                detail="Failed to fetch data from Alpaca"
            )

        data = response.json()
        trade_obj = data["trade"]
        services.latest_trade_cache[cache_key] = trade_obj
        return trade_obj
    except requests.exceptions.RequestException as e:
        logger.exception("Error fetching latest trade for %s: %s", symbol, str(e))
        raise HTTPException(
            status_code=503,
            detail="Alpaca API temporarily unavailable"
        )


@router.get("/latest-trades", response_model=dict[str, SimplifiedTrade], response_model_by_alias=False)
@limiter.limit("120/minute")
def get_latest_trades(symbols: str, request: Request):
    """Get the latest trades for comma-separated symbols, using one upstream request.

    Never served from cache. Symbols without a price are left out of the result.
    """
    # One malformed symbol makes Alpaca reject the whole request
    wanted = sorted({s for s in symbols.upper().split(",") if TICKER_PATTERN.match(s)})
    if not wanted:
        return {}
    if len(wanted) > 200:
        raise HTTPException(status_code=400, detail="Too many symbols (max 200)")

    try:
        response = services.http_session.get(
            "https://data.alpaca.markets/v2/stocks/trades/latest",
            params={"symbols": ",".join(wanted), "feed": "iex", "currency": "USD"},
            headers=ALPACA_HEADERS,
            timeout=10,
        )
    except requests.exceptions.RequestException:
        logger.exception("Error fetching latest trades")
        raise HTTPException(status_code=503, detail="Alpaca API temporarily unavailable")
    if response.status_code != 200:
        raise HTTPException(status_code=response.status_code, detail="Failed to fetch data from Alpaca")

    trades = response.json().get("trades") or {}
    services.latest_trade_cache.update(trades)
    return trades


@router.get("/bars/{symbol}", response_model=BarData)
@limiter.limit("120/minute")
def get_stock_bars(
        symbol: str,
        start_date: str,
        end_date: str,
        request: Request,
        timeframe: Optional[str] = "1Day",
        feed: Literal["iex", "sip"] = "iex",
):
    """Get historical bar data for a specific stock symbol

    - timeframe options: 1Min, 5Min, 15Min, 1Hour, 1Day, 1Week, 1Month
    - date format: YYYY-MM-DD
    - feed: iex covers one exchange in real time. sip covers all of them, so its
      daily close is the official one, but our plan can't read its last 15 minutes
    """
    symbol = validate_symbol(symbol)
    timeframe_map = {
        "1Min": TimeFrame.Minute,
        "5Min": TimeFrame.Minute,
        "15Min": TimeFrame.Minute,
        "1Hour": TimeFrame.Hour,
        "1Day": TimeFrame.Day,
        "1Week": TimeFrame.Week,
        "1Month": TimeFrame.Month
    }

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

    if feed == "sip":
        end = min(end, datetime.now(timezone.utc).replace(tzinfo=None) - timedelta(minutes=16))

    bar_request = StockBarsRequest(
        symbol_or_symbols=symbol,
        timeframe=tf,
        multiplier=multiplier if timeframe in ["5Min", "15Min"] else None,
        start=start,
        end=end,
        feed=DataFeed(feed),
        adjustment=Adjustment.SPLIT,
    )

    try:
        bars = services.client.get_stock_bars(bar_request)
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


@router.get("/market-status", response_model=MarketStatus)
@limiter.limit("120/minute")
def get_market_status(request: Request):
    """Return current market open status and upcoming open/close times."""
    cache_key = "market_status"
    if cache_key in services.market_status_cache:
        return services.market_status_cache[cache_key]

    url = f"{ALPACA_TRADING_BASE_URL}/v2/clock"

    try:
        resp = services.http_session.get(url, headers=ALPACA_HEADERS, timeout=10)
        if resp.status_code != 200:
            raise HTTPException(status_code=resp.status_code, detail="Failed to fetch market clock from Alpaca")
        result = resp.json()
        services.market_status_cache[cache_key] = result
        return result
    except requests.exceptions.RequestException as e:
        logger.exception("Error fetching market status: %s", str(e))
        raise HTTPException(
            status_code=503,
            detail="Alpaca API temporarily unavailable"
        )


@router.get("/market-hours")
@limiter.limit("120/minute")
def get_market_hours(start: date, end: date, request: Request):
    """Regular trading hours (Eastern) for each trading day in a range.

    Weekends and holidays are left out. Early closes are reflected in "close".
    """
    cache_key = (start, end)
    if cache_key in services.calendar_cache:
        return services.calendar_cache[cache_key]
    try:
        resp = services.http_session.get(
            f"{ALPACA_TRADING_BASE_URL}/v2/calendar",
            params={"start": start.isoformat(), "end": end.isoformat()},
            headers=ALPACA_HEADERS,
            timeout=10,
        )
    except requests.exceptions.RequestException:
        logger.exception("Error fetching market calendar")
        raise HTTPException(status_code=503, detail="Alpaca API temporarily unavailable")
    if resp.status_code != 200:
        raise HTTPException(status_code=resp.status_code, detail="Failed to fetch market calendar from Alpaca")
    days = [{"date": d["date"], "open": d["open"], "close": d["close"]} for d in resp.json()]
    services.calendar_cache[cache_key] = days
    return days


@router.get("/full-history/{symbol}")
@limiter.limit("60/minute")
def get_full_history(symbol: str, request: Request):
    """Closing prices from a stock's first trading day until now."""
    symbol = validate_symbol(symbol)
    if symbol in services.full_history_cache:
        return services.full_history_cache[symbol]
    try:
        history = services.yf_executor.submit(services.fetch_full_history, symbol).result(timeout=9)
    except FuturesTimeoutError:
        raise HTTPException(status_code=504, detail=f"Timeout fetching history for {symbol}")
    except Exception:
        logger.exception("Error fetching full history for %s", symbol)
        raise HTTPException(status_code=503, detail=f"Failed to fetch history for {symbol}")
    if history:
        services.full_history_cache[symbol] = history
    return history
