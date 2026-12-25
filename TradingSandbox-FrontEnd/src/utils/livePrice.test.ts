import { describe, it, expect } from 'vitest';
import { regularHoursOnly, splitAfterHours, withLiveTrade } from './livePrice';

const bar = (timestamp: string, closingPrice: number) => ({
    symbol: 'AAPL', timestamp, dateLabel: '12/23', closingPrice,
});
const prices = (bars: { closingPrice: number }[]) => bars.map(b => b.closingPrice);

describe('withLiveTrade', () => {
    const minutes = [bar('2026-12-23T18:00:00Z', 100), bar('2026-12-23T18:01:00Z', 101)];

    it('updates the last bar when the trade falls within it', () => {
        const result = withLiveTrade(minutes, { price: 105, timestamp: '2026-12-23T18:01:30Z' }, '1D');
        expect(prices(result)).toEqual([100, 105]);
        expect(prices(minutes)).toEqual([100, 101]); // input unchanged
    });

    it('adds a point when the trade is newer than the last bar', () => {
        const result = withLiveTrade(minutes, { price: 105, timestamp: '2026-12-23T18:02:05Z' }, '1D');
        expect(prices(result)).toEqual([100, 101, 105]);
    });

    it('ignores trades older than the last bar and trades after the close on 1D', () => {
        expect(withLiveTrade(minutes, { price: 1, timestamp: '2026-12-22T20:59:00Z' }, '1D')).toBe(minutes);
        expect(withLiveTrade(minutes, { price: 1, timestamp: '2026-12-23T21:30:00Z' }, '1D')).toBe(minutes);
    });

    it('does not draw the next morning onto the previous session', () => {
        expect(withLiveTrade(minutes, { price: 1, timestamp: '2026-12-24T14:31:00Z' }, '1D')).toBe(minutes);
    });

    it('labels a new day on daily charts with the Eastern date', () => {
        const days = [{ ...bar('2026-12-22T05:00:00Z', 100), dateLabel: '12/22' }];
        const result = withLiveTrade(days, { price: 105, timestamp: '2026-12-23T14:31:00Z' }, '1M');
        expect(result.map(b => b.dateLabel)).toEqual(['12/22', '12/23']);
        expect(prices(result)).toEqual([100, 105]);
        expect(prices(withLiveTrade(days, { price: 105, timestamp: '2026-12-22T20:00:00Z' }, '1M'))).toEqual([105]);
    });

    it('leaves an empty chart empty', () => {
        expect(withLiveTrade([], { price: 1, timestamp: '2026-12-23T18:00:00Z' }, '1D')).toEqual([]);
    });
});

describe('after hours on a half day', () => {
    const day = {
        previousClose: 140.81,
        close: 141.83 as number | null,
        hours: { open: '2026-12-24T09:30:00-05:00', close: '2026-12-24T13:00:00-05:00' },
    };
    const during = { price: 142, timestamp: '2026-12-24T17:00:00Z' };
    const after = { price: 141.06, timestamp: '2026-12-24T19:00:00Z' };

    it('does nothing during the session', () => {
        expect(splitAfterHours(during, { ...day, close: null }, 1)).toEqual({ regular: during, afterHours: null });
    });

    it('uses the official close, with later trades as after hours', () => {
        expect(splitAfterHours(after, day, 1)).toEqual({
            regular: { price: 141.83, timestamp: day.hours.close }, afterHours: 141.06,
        });
        expect(splitAfterHours(during, day, 1)).toEqual({
            regular: { price: 141.83, timestamp: during.timestamp }, afterHours: null,
        });
    });

    it('falls back to the last bar until the official close is out', () => {
        expect(splitAfterHours(after, { ...day, close: null }, 141.8).regular.price).toBe(141.8);
    });

    it('drops bars outside regular hours, closing early only on the half day', () => {
        const bars = [
            bar('2026-12-23T20:00:00Z', 1), // 3 PM the day before
            bar('2026-12-24T13:00:00Z', 2), // 8 AM
            bar('2026-12-24T14:30:00Z', 3), // 9:30 AM
            bar('2026-12-24T17:59:00Z', 4), // 12:59 PM
            bar('2026-12-24T18:00:00Z', 5), // 1 PM
        ];
        expect(prices(regularHoursOnly(bars, '1D', day))).toEqual([1, 3, 4]);
        expect(regularHoursOnly(bars, '1M', day)).toBe(bars);
    });
});
