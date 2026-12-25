import type { PriceData, TimePeriod } from '../services/api';
import { toETMinutes, MARKET_CLOSE } from './chartUtils';

export interface LiveTrade {
    price: number;
    timestamp: string;
}

const MINUTE = 60_000;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

/** How much time each bar covers, matching TimePeriods in the API. */
const BAR_LENGTH: Record<TimePeriod, number> = {
    '1D': MINUTE,
    '1W': HOUR,
    '1M': DAY,
    '3M': DAY,
    '6M': DAY,
    '1Y': DAY,
    '5Y': 7 * DAY,
};

/**
 * Brings the end of a price chart up to the latest trade: updates the last bar if
 * the trade falls within it, otherwise adds a point. It goes by when the trade
 * happened, not the current time, so nothing is added while the market is closed.
 */
export function withLiveTrade(bars: PriceData[], trade: LiveTrade | null, period: TimePeriod): PriceData[] {
    if (!trade || bars.length === 0) return bars;

    const last = bars[bars.length - 1];
    const age = new Date(trade.timestamp).getTime() - new Date(last.timestamp).getTime();
    if (Number.isNaN(age) || age < 0) return bars;
    // The 1D chart ends at the close
    if (period === '1D' && toETMinutes(trade.timestamp) > MARKET_CLOSE) return bars;

    if (age < BAR_LENGTH[period]) {
        return [...bars.slice(0, -1), { ...last, closingPrice: trade.price }];
    }
    return [...bars, {
        ...last,
        timestamp: trade.timestamp,
        dateLabel: new Date(trade.timestamp).toLocaleDateString('en-US', {
            timeZone: 'America/New_York', month: 'numeric', day: 'numeric',
        }),
        closingPrice: trade.price,
    }];
}
