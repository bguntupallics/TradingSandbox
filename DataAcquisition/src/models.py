from datetime import datetime
from typing import Optional

from pydantic import BaseModel, Field, ConfigDict


class SimplifiedTrade(BaseModel):
    price: float = Field(..., alias="p")
    timestamp: datetime = Field(..., alias="t")
    volume: int = Field(..., alias="s")

    model_config = ConfigDict(
        populate_by_name=True,
    )


class BarData(BaseModel):
    symbol: str
    start_date: datetime
    end_date: datetime
    timeframe: str = "1Hour"
    bars: dict


class MarketStatus(BaseModel):
    is_open: bool
    next_open: datetime
    next_close: datetime


class StockSuggestion(BaseModel):
    symbol: str
    name: str
    exchange: str


class StockSearchResult(BaseModel):
    suggestions: list[StockSuggestion]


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
