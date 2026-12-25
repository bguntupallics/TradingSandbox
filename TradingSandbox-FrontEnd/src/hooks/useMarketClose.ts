import { useEffect, useState } from 'react';
import { fetchMarketHours } from '../services/api';
import { MARKET_CLOSE, toETDate, toETMinutes } from '../utils/chartUtils';

/** When the market closes today, in minutes since midnight ET. Earlier on half days. */
export function useMarketClose(): number {
    const [close, setClose] = useState(MARKET_CLOSE);

    useEffect(() => {
        let current = true;
        fetchMarketHours(toETDate(new Date().toISOString()))
            .then((hours) => { if (current && hours) setClose(toETMinutes(hours.close)); })
            .catch(() => {});
        return () => { current = false; };
    }, []);

    return close;
}
