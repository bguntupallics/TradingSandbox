import logging
from datetime import datetime, timedelta
from typing import List

from fastapi import APIRouter, HTTPException
from slowapi import Limiter
from slowapi.util import get_remote_address
from starlette.requests import Request

from src import services

logger = logging.getLogger(__name__)
limiter = Limiter(key_func=get_remote_address)

router = APIRouter()


@router.post("/splits/batch")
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
        services.yf_executor.submit(services.fetch_splits, s.upper().strip(), cutoff): s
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
