import { useEffect, useState } from 'react';
import { fetchPortfolioClose, type PortfolioClose } from '../services/api';

/** The portfolio at the last close, or null while the market is open. Checked every minute. */
export function usePortfolioClose(): PortfolioClose | null {
    const [close, setClose] = useState<PortfolioClose | null>(null);

    useEffect(() => {
        let current = true;
        const load = () => {
            fetchPortfolioClose()
                .then((result) => { if (current) setClose(result); })
                .catch(() => {});
        };
        load();
        const timer = setInterval(load, 60_000);
        return () => {
            current = false;
            clearInterval(timer);
        };
    }, []);

    return close;
}
