import type { PriceData, StockDay, TimePeriod } from '../services/api';
import { toETDate, toETMinutes, MARKET_CLOSE, MARKET_OPEN } from './chartUtils';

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
    'ALL': DAY,
};

export interface SplitPrice {
    /** The latest regular-hours price: the official close once the market has closed. */
    regular: LiveTrade;
    /** The latest price if it traded after the close, otherwise null. */
    afterHours: number | null;
}

/**
 * Separates the regular-hours price from after-hours trading. For the first few
 * minutes after the close, before the official price is out, it uses `lastBarPrice`,
 * the last regular-hours price on the chart.
 */
export function splitAfterHours(trade: LiveTrade, day: StockDay | null, lastBarPrice: number | null): SplitPrice {
    if (!day?.hours) return { regular: trade, afterHours: null };

    const closing = day.hours.close;
    if (new Date(trade.timestamp) <= new Date(closing)) {
        return { regular: { ...trade, price: day.close ?? trade.price }, afterHours: null };
    }
    const price = day.close ?? lastBarPrice;
    if (price === null) return { regular: trade, afterHours: null };
    return { regular: { price, timestamp: closing }, afterHours: trade.price };
}

/** Drops pre-market and after-hours bars from the 1D and 1W charts. */
export function regularHoursOnly(bars: PriceData[], period: TimePeriod, day: StockDay | null): PriceData[] {
    if (period !== '1D' && period !== '1W') return bars;
    // Hourly bars start on the hour, so the 9 AM bar contains the 9:30 open
    const open = period === '1D' ? MARKET_OPEN : 9 * 60;
    const early = day?.hours;
    return bars.filter(b => {
        const minutes = toETMinutes(b.timestamp);
        const close = early && toETDate(b.timestamp) === toETDate(early.close) ? toETMinutes(early.close) : MARKET_CLOSE;
        return minutes >= open && minutes < close;
    });
}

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
    if (period === '1D') {
        // The chart covers one session, which before the open is the previous day's
        const minutes = toETMinutes(trade.timestamp);
        if (toETDate(trade.timestamp) !== toETDate(last.timestamp)) return bars;
        if (minutes < MARKET_OPEN || minutes > MARKET_CLOSE) return bars;
    }

    if (age < BAR_LENGTH[period]) {
        return [...bars.slice(0, -1), { ...last, closingPrice: trade.price }];
    }
    return [...bars, {
        ...last,
        timestamp: trade.timestamp,
        dateLabel: new Date(trade.timestamp).toLocaleDateString('en-US', {
            timeZone: 'America/New_York',
            ...(period === '5Y' || period === 'ALL'
                ? { month: 'short', day: 'numeric', year: 'numeric' }
                : { month: 'numeric', day: 'numeric' }),
        }),
        closingPrice: trade.price,
    }];
}
