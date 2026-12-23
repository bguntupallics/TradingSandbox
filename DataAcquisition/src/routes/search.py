import logging

from fastapi import APIRouter, HTTPException
from concurrent.futures import TimeoutError as FuturesTimeoutError
from slowapi import Limiter
from slowapi.util import get_remote_address
from starlette.requests import Request

from src import services
from src.config import validate_symbol
from src.models import StockSearchResult, CompanyInfo

logger = logging.getLogger(__name__)
limiter = Limiter(key_func=get_remote_address)

router = APIRouter()


@router.get("/search/{query}", response_model=StockSearchResult)
@limiter.limit("300/minute")
def search_stocks(query: str, request: Request, limit: int = 10):
    """Search for stocks by symbol or name.

    Returns matching tradable US stocks from the cached asset list.
    """
    if not query:
        return {"suggestions": []}

    limit = min(limit, 25)
    query = query.upper().strip()

    try:
        assets = services.get_assets()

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
            0 if x["symbol"] == query else 1,
            0 if x["symbol"].startswith(query) else 1,
            len(x["symbol"])
        ))

        return {"suggestions": suggestions[:limit]}

    except Exception as e:
        logger.exception("Error searching stocks: %s", str(e))
        raise HTTPException(
            status_code=503,
            detail="Stock search temporarily unavailable"
        )


@router.get("/validate/{symbol}")
@limiter.limit("300/minute")
def validate_stock_symbol(symbol: str, request: Request):
    """Validate if a stock symbol exists and is tradable.

    Uses the cached asset list for instant lookups.
    Returns symbol info if valid, 404 if not found.
    """
    symbol = validate_symbol(symbol)

    try:
        assets = services.get_assets()
    except Exception as e:
        logger.exception("Error loading asset list: %s", str(e))
        raise HTTPException(
            status_code=503,
            detail="Stock validation temporarily unavailable"
        )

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


@router.get("/company-info/{symbol}", response_model=CompanyInfo)
@limiter.limit("60/minute")
def get_company_info(symbol: str, request: Request):
    """Get company info and key statistics for a stock symbol."""
    symbol = validate_symbol(symbol)

    if symbol in services.company_info_cache:
        return services.company_info_cache[symbol]

    try:
        future = services.yf_executor.submit(services.fetch_yf_info, symbol)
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
    services.company_info_cache[symbol] = result
    return result
