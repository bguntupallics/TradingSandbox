import { describe, it, expect } from 'vitest';
import { withLiveTrade } from './livePrice';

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
