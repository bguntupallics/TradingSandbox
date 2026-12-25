import { useState, useEffect } from 'react';
import { executeTrade, fetchMarketStatus, fetchApi, fetchSharesOwned, getErrorMessage } from '../services/api';
import type { TradeResult } from '../services/api';
import { useToast } from '../contexts/ToastContext';
import { describeShares, formatDollars, formatShares } from '../utils/shares';

interface TradePanelProps {
    symbol: string;
    latestPrice: number | null;
    onTradeComplete: () => void;
}

type TradeType = 'BUY' | 'SELL';
type Unit = 'shares' | 'dollars';

const MIN_DOLLARS = 1;
const DECIMALS: Record<Unit, number> = { shares: 6, dollars: 2 };

/** "$50.00 of AAPL" or "2.5 shares of AAPL" */
const describeOrder = (order: { quantity: number; amount: number | null; symbol: string }) =>
    `${order.amount !== null ? formatDollars(order.amount) : describeShares(order.quantity)} of ${order.symbol}`;

export default function TradePanel({ symbol, latestPrice, onTradeComplete }: TradePanelProps) {
    const [tradeType, setTradeType] = useState<TradeType>('BUY');
    const [unit, setUnit] = useState<Unit>('shares');
    const [input, setInput] = useState('');
    const [marketOpen, setMarketOpen] = useState<boolean | null>(null);
    const [balance, setBalance] = useState<number | null>(null);
    const [sharesOwned, setSharesOwned] = useState<number | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [showConfirmation, setShowConfirmation] = useState(false);
    const [result, setResult] = useState<TradeResult | null>(null);
    const [error, setError] = useState<string | null>(null);
    const { showToast } = useToast();

    useEffect(() => {
        fetchMarketStatus()
            .then(status => setMarketOpen(status.open))
            .catch(() => setMarketOpen(null));

        fetchApi<number>('/api/account/balance')
            .then(setBalance)
            .catch(() => {});
    }, []);

    // Go back to entering an order, discarding any review, result or error
    const edit = () => {
        setShowConfirmation(false);
        setResult(null);
        setError(null);
    };

    // Reset state when symbol changes
    useEffect(() => {
        setInput('');
        edit();
        setSharesOwned(null);
        let current = true;
        fetchSharesOwned(symbol)
            .then(shares => { if (current) setSharesOwned(shares); })
            .catch(() => {});
        return () => { current = false; };
    }, [symbol]);

    const isBuy = tradeType === 'BUY';
    const inDollars = unit === 'dollars';
    const value = parseFloat(input);
    const hasValue = value > 0;

    const estimatedShares = !hasValue ? 0 : !inDollars ? value : latestPrice ? value / latestPrice : 0;
    const estimatedTotal = !hasValue ? 0 : inDollars ? value : value * (latestPrice ?? 0);
    const ownedValue = sharesOwned !== null && latestPrice !== null ? sharesOwned * latestPrice : null;

    // Compared in cents, like the server does, so the value shown can be sold
    const cents = (n: number) => Math.round(n * 100);
    const problem = (() => {
        if (!hasValue) return null;
        if (inDollars && value < MIN_DOLLARS) return `Dollar orders must be at least ${formatDollars(MIN_DOLLARS)}`;
        if (isBuy) {
            return balance !== null && estimatedTotal > balance ? 'Insufficient funds for this order' : null;
        }
        if (sharesOwned === 0) return `You don't own any ${symbol}`;
        if (inDollars
            ? ownedValue !== null && cents(value) > cents(ownedValue)
            : sharesOwned !== null && value > sharesOwned) {
            return `You only have ${describeShares(sharesOwned!)}${ownedValue !== null ? ` (${formatDollars(ownedValue)})` : ''}`;
        }
        return null;
    })();

    const handleInputChange = (text: string) => {
        if (new RegExp(`^\\d*\\.?\\d{0,${DECIMALS[unit]}}$`).test(text)) {
            setInput(text);
            edit();
        }
    };

    const changeUnit = (next: Unit) => {
        if (next === unit) return;
        setUnit(next);
        setInput(''); // 100 shares and $100 are very different orders
        edit();
    };

    const handleSellAll = () => {
        if (!sharesOwned) return;
        // In shares, so it still sells everything if the price moves first
        setUnit('shares');
        setInput(sharesOwned.toFixed(DECIMALS.shares).replace(/\.?0+$/, ''));
        edit();
    };

    const handleReview = () => {
        if (!hasValue || problem) return;
        edit();
        setShowConfirmation(true);
    };

    const handleSubmit = async () => {
        if (!hasValue) return;
        setIsSubmitting(true);
        setError(null);

        try {
            const tradeResult = await executeTrade({
                symbol,
                type: tradeType,
                ...(inDollars ? { amount: value } : { quantity: value }),
            });
            setResult(tradeResult);
            setBalance(tradeResult.remainingCashBalance);
            setShowConfirmation(false);
            setInput('');
            fetchSharesOwned(symbol).then(setSharesOwned).catch(() => {});
            onTradeComplete();

            if (tradeResult.queued) {
                showToast(`Order queued: ${tradeType} ${describeOrder(tradeResult)}`, 'info');
            } else {
                showToast(`${isBuy ? 'Bought' : 'Sold'} ${describeShares(tradeResult.quantity)} of ${symbol}`, 'success');
            }
        } catch (err) {
            const msg = getErrorMessage(err);
            setError(msg);
            setShowConfirmation(false);
            showToast(msg, 'error');
        } finally {
            setIsSubmitting(false);
        }
    };

    const order = { symbol, quantity: inDollars ? 0 : value, amount: inDollars ? value : null };

    return (
        <div className="trade-panel panel">
            <h3>Trade {symbol}</h3>

            {marketOpen === false && (
                <div className="market-closed-banner" style={{
                    backgroundColor: 'rgba(100, 149, 237, 0.12)',
                    color: '#6495ed',
                    borderColor: 'rgba(100, 149, 237, 0.25)',
                }}>
                    Market is closed. Orders will be queued and executed at next market open.
                </div>
            )}

            <div className="trade-type-toggle">
                <button
                    className={`trade-type-btn buy ${isBuy ? 'active' : ''}`}
                    onClick={() => { setTradeType('BUY'); edit(); }}
                    disabled={isSubmitting}
                >
                    Buy
                </button>
                <button
                    className={`trade-type-btn sell ${!isBuy ? 'active' : ''}`}
                    onClick={() => { setTradeType('SELL'); edit(); }}
                    disabled={isSubmitting}
                >
                    Sell
                </button>
            </div>

            <div className="trade-form">
                <div className="trade-price-info">
                    <span className="text-secondary" id="trade-unit-label">{isBuy ? 'Buy' : 'Sell'} in</span>
                    <div className="trade-unit-toggle" role="group" aria-labelledby="trade-unit-label">
                        {(['shares', 'dollars'] as const).map(u => (
                            <button
                                key={u}
                                type="button"
                                className={`trade-unit-btn ${unit === u ? 'active' : ''}`}
                                aria-pressed={unit === u}
                                onClick={() => changeUnit(u)}
                                disabled={isSubmitting}
                            >
                                {u === 'shares' ? 'Shares' : 'Dollars'}
                            </button>
                        ))}
                    </div>
                </div>

                <label className="trade-label">
                    {inDollars ? 'Amount' : 'Shares'}
                    <span className="trade-input-wrap">
                        {inDollars && <span className="trade-input-prefix" aria-hidden="true">$</span>}
                        <input
                            type="text"
                            inputMode="decimal"
                            className={`trade-input ${inDollars ? 'with-prefix' : ''}`}
                            placeholder={inDollars ? '0.00' : '0'}
                            value={input}
                            onChange={e => handleInputChange(e.target.value)}
                            disabled={isSubmitting}
                        />
                    </span>
                </label>

                {latestPrice !== null && (
                    <div className="trade-price-info">
                        <span className="text-secondary">Market Price</span>
                        <span>${latestPrice.toFixed(2)}</span>
                    </div>
                )}

                {hasValue && latestPrice !== null && (
                    <div className="trade-estimate">
                        <span className="text-secondary">
                            {inDollars ? 'Estimated Shares' : `Estimated ${isBuy ? 'Cost' : 'Credit'}`}
                        </span>
                        <span>{inDollars ? formatShares(estimatedShares) : formatDollars(estimatedTotal)}</span>
                    </div>
                )}

                {isBuy && balance !== null && (
                    <div className="trade-balance-info">
                        <span className="text-secondary">Buying Power</span>
                        <span>{formatDollars(balance)}</span>
                    </div>
                )}

                {!isBuy && sharesOwned !== null && (
                    <div className="trade-balance-info">
                        <span className="text-secondary">You Own</span>
                        <span>
                            {describeShares(sharesOwned)}
                            {sharesOwned > 0 && ownedValue !== null && ` (${formatDollars(ownedValue)})`}
                            {sharesOwned > 0 && (
                                <button type="button" className="trade-sell-all" onClick={handleSellAll} disabled={isSubmitting}>
                                    Sell all
                                </button>
                            )}
                        </span>
                    </div>
                )}

                {problem && (
                    <p style={{ color: 'var(--accent-red)', fontSize: '0.85rem', margin: '0.5rem 0 0' }}>
                        {problem}
                    </p>
                )}
            </div>

            {!showConfirmation && !result && (
                <button
                    className={`trade-submit-btn ${isBuy ? 'buy' : 'sell'}`}
                    onClick={handleReview}
                    disabled={!hasValue || isSubmitting || problem !== null}
                >
                    Review {isBuy ? 'Buy' : 'Sell'} Order
                </button>
            )}

            {showConfirmation && (
                <div className="trade-confirmation">
                    <p>
                        {isBuy ? 'Buy' : 'Sell'} <strong>{describeOrder(order)}</strong>
                        {latestPrice !== null && ` at ~$${latestPrice.toFixed(2)} per share`}
                    </p>
                    {marketOpen === false && (
                        <p className="text-secondary" style={{ fontSize: '0.85rem' }}>
                            This order will be queued and executed at the next market open.
                            {inDollars && ' The number of shares will depend on the price then.'}
                        </p>
                    )}
                    <p className="trade-confirm-total">
                        {inDollars
                            ? <>Estimated shares: <strong>{formatShares(estimatedShares)}</strong></>
                            : <>Estimated total: <strong>{formatDollars(estimatedTotal)}</strong></>}
                    </p>
                    <div className="trade-confirm-buttons">
                        <button
                            className={`trade-submit-btn ${isBuy ? 'buy' : 'sell'}`}
                            onClick={handleSubmit}
                            disabled={isSubmitting}
                        >
                            {isSubmitting ? 'Placing Order...' : `Confirm ${isBuy ? 'Buy' : 'Sell'}`}
                        </button>
                        <button className="trade-cancel-btn" onClick={() => setShowConfirmation(false)} disabled={isSubmitting}>
                            Cancel
                        </button>
                    </div>
                </div>
            )}

            {result && (
                <div className={result.queued ? 'trade-queued' : 'trade-success'}>
                    {result.queued ? (
                        <>
                            <p>Order queued!</p>
                            <p>
                                {result.type === 'BUY' ? 'Buy' : 'Sell'} {describeOrder(result)} will execute at next
                                market open.
                            </p>
                        </>
                    ) : (
                        <>
                            <p>Order filled!</p>
                            <p>
                                {result.type === 'BUY' ? 'Bought' : 'Sold'} {describeShares(result.quantity)} of{' '}
                                {result.symbol} at ${result.pricePerShare.toFixed(2)}
                            </p>
                            <p className="text-secondary">
                                Total: {formatDollars(result.totalCost)} | Remaining Balance:{' '}
                                {formatDollars(result.remainingCashBalance)}
                            </p>
                        </>
                    )}
                </div>
            )}

            {error && <div className="trade-error">{error}</div>}
        </div>
    );
}
