import { useEffect, useState } from 'react';
import { fetchMarketHours } from '../services/api';
import { MARKET_CLOSE, toETMinutes } from '../utils/chartUtils';

/** When the market closes on a date (YYYY-MM-DD), in minutes since midnight ET. Earlier on half days. */
export function useMarketClose(date: string | null): number {
    const [close, setClose] = useState(MARKET_CLOSE);

    useEffect(() => {
        if (!date) return;
        let current = true;
        fetchMarketHours(date)
            .then((hours) => { if (current) setClose(hours ? toETMinutes(hours.close) : MARKET_CLOSE); })
            .catch(() => {});
        return () => { current = false; };
    }, [date]);

    return close;
}
