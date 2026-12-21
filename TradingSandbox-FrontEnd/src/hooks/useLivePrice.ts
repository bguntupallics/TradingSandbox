import { useState, useEffect, useRef, useCallback, useMemo } from 'react';
import { priceWebSocket } from '../services/websocket';

/**
 * Subscribe to live price updates for a single symbol.
 * Returns the latest price and timestamp — starts with initialPrice
 * so the page isn't blank before the WebSocket connects.
 */
export function useLivePrice(
    symbol: string | null,
    initialPrice: number | null
): { price: number | null; timestamp: string | null } {
    const [price, setPrice] = useState<number | null>(initialPrice);
    const [timestamp, setTimestamp] = useState<string | null>(null);

    // Keep initial price in sync when it arrives from HTTP
    const initialPriceRef = useRef(initialPrice);
    useEffect(() => {
        if (initialPrice !== null && initialPriceRef.current === null) {
            setPrice(initialPrice);
        }
        initialPriceRef.current = initialPrice;
    }, [initialPrice]);

    useEffect(() => {
        if (!symbol) return;

        const unsubscribe = priceWebSocket.subscribe(
            [symbol],
            (_sym, newPrice, ts) => {
                setPrice(newPrice);
                setTimestamp(ts);
            }
        );

        return unsubscribe;
    }, [symbol]);

    return { price, timestamp };
}

/**
 * Subscribe to live price updates for multiple symbols.
 * Returns a Record<symbol, price> — starts with initialPrices
 * so the page isn't blank before the WebSocket connects.
 */
export function useLivePrices(
    symbols: string[],
    initialPrices: Record<string, number>
): Record<string, number> {
    const [prices, setPrices] = useState<Record<string, number>>(initialPrices);

    // Update when initial prices change (e.g. HTTP fetch completes)
    const initialRef = useRef(initialPrices);
    useEffect(() => {
        const prev = initialRef.current;
        const hasNew = Object.keys(initialPrices).some(
            (k) => !(k in prev) || prev[k] !== initialPrices[k]
        );
        if (hasNew) {
            setPrices((p) => ({ ...initialPrices, ...p }));
        }
        initialRef.current = initialPrices;
    }, [initialPrices]);

    const handleUpdate = useCallback(
        (sym: string, newPrice: number) => {
            setPrices((prev) => {
                if (prev[sym] === newPrice) return prev;
                return { ...prev, [sym]: newPrice };
            });
        },
        []
    );

    // Stable symbol list key to avoid re-subscribing on every render
    const symbolsKey = useMemo(() => [...symbols].sort().join(','), [symbols]);

    useEffect(() => {
        const syms = symbolsKey.split(',').filter(Boolean);
        if (syms.length === 0) return;

        const unsubscribe = priceWebSocket.subscribe(syms, handleUpdate);
        return unsubscribe;
    }, [symbolsKey, handleUpdate]);

    return prices;
}
