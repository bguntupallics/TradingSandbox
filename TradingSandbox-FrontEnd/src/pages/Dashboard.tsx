import { useState, useEffect, useMemo, useRef } from 'react';
import {
    fetchPortfolio,
    fetchTradeHistory,
    fetchPendingOrders,
    cancelPendingOrder,
    fetchWatchlist,
    removeFromWatchlist,
    fetchPortfolioHistory,
    getErrorMessage,
} from '../services/api';
import type {
    PortfolioData,
    TradeHistoryItem,
    PendingOrder,
    WatchlistItem,
    PortfolioSnapshot,
} from '../services/api';
import { useNavigate } from 'react-router-dom';
import { Star, X } from 'lucide-react';
import { useToast } from '../contexts/ToastContext';
import { useLivePrices } from '../hooks/useLivePrice';
import { useMarketClose } from '../hooks/useMarketClose';
import { usePortfolioClose } from '../hooks/usePortfolioClose';
import PriceChange from '../components/PriceChange';
import { describeShares, formatDollars, formatShares } from '../utils/shares';
import UnifiedChart from '../components/UnifiedChart';
import { toETDate, toETMinutes, formatMarketTime, MARKET_OPEN, pickCategoryTicks, sessionTicks } from '../utils/chartUtils';
type HistoryPeriod = '1D' | '1W' | '1M' | '3M' | '6M' | '1Y' | '5Y' | 'ALL';

const HISTORY_DAYS: Record<HistoryPeriod, number> = {
    '1D': 1,
    '1W': 7,
    '1M': 30,
    '3M': 90,
    '6M': 180,
    '1Y': 365,
    '5Y': 1825,
    'ALL': 9999,
};

const formatCurrency = (val: number) =>
    '$' + Math.abs(val).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 });

const formatDate = (dateStr: string) => {
    const date = new Date(dateStr);
    return date.toLocaleDateString('en-US', { month: 'short', day: 'numeric' });
};


export default function Dashboard() {
    const [portfolio, setPortfolio] = useState<PortfolioData | null>(null);
    const [trades, setTrades] = useState<TradeHistoryItem[]>([]);
    const [pendingOrders, setPendingOrders] = useState<PendingOrder[]>([]);
    const [watchlist, setWatchlist] = useState<WatchlistItem[]>([]);
    const [historyPeriod, setHistoryPeriod] = useState<HistoryPeriod>('1D');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const portfolioClose = usePortfolioClose();
    const navigate = useNavigate();
    const { showToast } = useToast();

    // Cache all period data so switching is instant
    const historyCache = useRef<Partial<Record<HistoryPeriod, PortfolioSnapshot[]>>>({});
    const [portfolioHistory, setPortfolioHistory] = useState<PortfolioSnapshot[]>([]);

    useEffect(() => {
        Promise.all([
            fetchPortfolio(),
            fetchTradeHistory(),
            fetchPendingOrders(),
            fetchWatchlist(),
            fetchPortfolioHistory(HISTORY_DAYS['1D']),
        ])
            .then(([portfolioData, tradeData, orders, watchlistData, history]) => {
                setPortfolio(portfolioData);
                setTrades(tradeData);
                setPendingOrders(orders);
                setWatchlist(watchlistData);
                historyCache.current['1D'] = history;
                setPortfolioHistory(history);
                setError(null);
            })
            .catch((err: unknown) => {
                setError(getErrorMessage(err));
            })
            .finally(() => setLoading(false));

        // Prefetch all other periods in the background
        const otherPeriods: HistoryPeriod[] = ['1W', '1M', '3M', '6M', '1Y', '5Y', 'ALL'];
        otherPeriods.forEach(p => {
            fetchPortfolioHistory(HISTORY_DAYS[p])
                .then(data => { historyCache.current[p] = data; })
                .catch(() => {});
        });
    }, []);

    // Switch to cached data instantly when period changes. 1D and 1W then refresh
    // every minute, picking up each new minutely (1D) or hourly (1W) value. Between
    // refreshes, live prices move the last point.
    useEffect(() => {
        if (loading) return;
        let current = true;
        const refresh = () => {
            fetchPortfolioHistory(HISTORY_DAYS[historyPeriod])
                .then(data => {
                    historyCache.current[historyPeriod] = data;
                    if (current) setPortfolioHistory(data);
                })
                .catch(() => {});
        };

        const cached = historyCache.current[historyPeriod];
        if (cached) setPortfolioHistory(cached);
        const updates = historyPeriod === '1D' || historyPeriod === '1W';
        if (updates || !cached) refresh();
        const timer = updates ? setInterval(refresh, 60_000) : undefined;
        return () => {
            current = false;
            clearInterval(timer);
        };
    }, [historyPeriod, loading]);

    // Live price subscriptions for holdings + watchlist
    const liveSymbols = useMemo(() => {
        const syms: string[] = [];
        if (portfolio) {
            portfolio.holdings.forEach((h) => syms.push(h.symbol));
        }
        watchlist.forEach((w) => syms.push(w.symbol));
        return [...new Set(syms)];
    }, [portfolio, watchlist]);

    const initialPrices = useMemo(() => {
        const prices: Record<string, number> = {};
        if (portfolio) {
            portfolio.holdings.forEach((h) => {
                prices[h.symbol] = h.currentPrice;
            });
        }
        watchlist.forEach((w) => {
            if (w.currentPrice !== null) {
                prices[w.symbol] = w.currentPrice;
            }
        });
        return prices;
    }, [portfolio, watchlist]);

    const latestPrices = useLivePrices(liveSymbols, initialPrices);
    // After the close, a holding that hasn't traded since is worth its official close,
    // which can differ by a few cents from the last trade in our price feed
    const livePrices = useMemo(
        () => ({ ...latestPrices, ...portfolioClose?.unchangedPrices }),
        [latestPrices, portfolioClose],
    );

    // Compute live portfolio value from WebSocket prices
    // Must be before early returns to satisfy Rules of Hooks
    const livePortfolioValue = useMemo(() => {
        if (!portfolio) return null;
        let holdingsVal = 0;
        portfolio.holdings.forEach(h => {
            const price = livePrices[h.symbol] ?? h.currentPrice;
            holdingsVal += price * h.quantity;
        });
        return holdingsVal + portfolio.cashBalance + portfolio.reservedCash;
    }, [portfolio, livePrices]);

    // Portfolio chart data — always show chart, flat line if no history
    const isIntraday = historyPeriod === '1D';
    const isWeekly = historyPeriod === '1W';
    // The 1D chart shows the latest session, which isn't today on weekends or before the open
    const lastEntry = portfolioHistory[portfolioHistory.length - 1];
    const sessionDate = isIntraday && lastEntry ? toETDate(lastEntry.date) : null;
    const marketClose = useMarketClose(sessionDate);
    // Charts end at the close; after-hours moves are only shown in the header
    const chartValue = portfolioClose?.value ?? livePortfolioValue;
    // Check if the history data spans a year boundary (e.g. Dec → Jan).
    const spansYears = useMemo(() => {
        if (portfolioHistory.length < 2) return false;
        const firstYear = new Date(portfolioHistory[0].date).getFullYear();
        const lastYear = new Date(portfolioHistory[portfolioHistory.length - 1].date).getFullYear();
        return firstYear !== lastYear;
    }, [portfolioHistory]);

    const dateOpts: Intl.DateTimeFormatOptions = spansYears
        ? { month: 'short', day: 'numeric', year: '2-digit' }
        : { month: 'short', day: 'numeric' };

    const chartData = useMemo(() => {
        const totalValue = portfolio?.totalPortfolioValue ?? 0;

        if (portfolioHistory.length === 0) {
            if (isIntraday) {
                return [
                    { x: MARKET_OPEN as string | number, y: totalValue },
                    { x: marketClose as string | number, y: totalValue },
                ];
            }
            return [
                { x: 'Start' as string | number, y: totalValue },
                { x: 'Now' as string | number, y: totalValue },
            ];
        }

        if (isIntraday) {
            const data: { x: string | number; y: number }[] = portfolioHistory.map(s => ({
                x: toETMinutes(s.date),
                y: s.totalValue,
            }));

            if (portfolioClose) {
                data[data.length - 1].y = portfolioClose.value;
            } else if (livePortfolioValue !== null && sessionDate === toETDate(new Date().toISOString())) {
                // Append/update a live point from WebSocket prices
                const nowMinutes = Math.min(toETMinutes(new Date().toISOString()), marketClose);
                const lastPoint = data[data.length - 1];
                if (lastPoint && lastPoint.x === nowMinutes) {
                    lastPoint.y = livePortfolioValue;
                } else {
                    data.push({ x: nowMinutes, y: livePortfolioValue });
                }
            }

            return data;
        }

        // The last entry is today, so keep it in step with the live value in the header
        const lastIndex = portfolioHistory.length - 1;
        const valueAt = (s: PortfolioSnapshot, i: number) =>
            i === lastIndex && chartValue !== null ? chartValue : s.totalValue;

        // For 1W (hourly values), use numeric index as x to avoid duplicate category labels
        if (isWeekly) {
            return portfolioHistory.map((s, i) => ({
                x: i as string | number,
                y: valueAt(s, i),
            }));
        }

        return portfolioHistory.map((s, i) => ({
            // Daily dates have no time, so they parse as midnight UTC
            x: new Date(s.date).toLocaleDateString('en-US', { ...dateOpts, timeZone: 'UTC' }) as string | number,
            y: valueAt(s, i),
        }));
    }, [portfolioHistory, historyPeriod, livePortfolioValue, portfolio, isIntraday, isWeekly, spansYears, dateOpts, marketClose, chartValue, portfolioClose, sessionDate]);

    const chartPositive = chartData.length >= 2
        ? chartData[chartData.length - 1].y >= chartData[0].y
        : true;

    const yAxisRange = useMemo(() => {
        if (chartData.length === 0) return { min: 0, max: 1, range: 1 };
        const values = chartData.map(d => d.y);
        const min = Math.min(...values);
        const max = Math.max(...values);
        return { min, max, range: max - min };
    }, [chartData]);

    const yAxisFormatter = useMemo(() => {
        const { range } = yAxisRange;

        return (v: number): string => {
            if (range < 500) {
                return `$${v.toLocaleString(undefined, { minimumFractionDigits: 0, maximumFractionDigits: 0 })}`;
            }
            if (v >= 1_000_000) {
                const decimals = range < 10_000 ? 3 : range < 100_000 ? 2 : 1;
                return `$${(v / 1_000_000).toFixed(decimals)}M`;
            }
            if (v >= 1_000) {
                const decimals = range < 5_000 ? 2 : range < 50_000 ? 1 : 0;
                return `$${(v / 1_000).toFixed(decimals)}k`;
            }
            return `$${v.toFixed(0)}`;
        };
    }, [yAxisRange]);

    // For 1W, compute tick positions (first index of each trading day) and a formatter
    const weeklyTickConfig = useMemo(() => {
        if (!isWeekly || portfolioHistory.length === 0) return undefined;
        const seen = new Set<string>();
        const ticks: number[] = [];
        const indexToLabel: Record<number, string> = {};
        portfolioHistory.forEach((s, i) => {
            const dayKey = new Date(s.date).toLocaleDateString('en-US', {
                timeZone: 'America/New_York',
                year: 'numeric', month: '2-digit', day: '2-digit',
            });
            if (!seen.has(dayKey)) {
                seen.add(dayKey);
                ticks.push(i);
                indexToLabel[i] = new Date(s.date).toLocaleDateString('en-US', {
                    ...dateOpts,
                    timeZone: 'America/New_York',
                });
            }
        });
        const formatter = (idx: number) => indexToLabel[idx] ?? '';
        return { ticks, formatter };
    }, [isWeekly, portfolioHistory, dateOpts]);

    const dashboardXAxisConfig = useMemo(() => {
        if (isIntraday) {
            return {
                type: 'number' as const,
                domain: [MARKET_OPEN, marketClose] as [number, number],
                ticks: sessionTicks(marketClose, 30) as (number | string)[],
                tickFormatter: formatMarketTime,
                interval: 'preserveStartEnd' as const,
                allowDataOverflow: true,
            };
        }
        if (weeklyTickConfig) {
            return {
                type: 'number' as const,
                domain: [0, chartData.length - 1] as [number, number],
                ticks: weeklyTickConfig.ticks as (number | string)[],
                tickFormatter: weeklyTickConfig.formatter,
                interval: 0 as number,
            };
        }
        {
            // Skip the first tick to avoid overlapping with y-axis labels
            const ticks = pickCategoryTicks(chartData);
            if (ticks.length > 2) ticks.shift();
            return {
                type: 'category' as const,
                ticks: ticks as (number | string)[],
                interval: 0 as number,
            };
        }
    }, [isIntraday, chartData, weeklyTickConfig, marketClose]);

    const dashboardYAxisConfig = useMemo(() => {
        const { min, max, range } = yAxisRange;
        // When data is flat or nearly flat, Recharts can't generate ticks from auto domain.
        // Provide an explicit domain with padding so the y-axis renders labels.
        const domain: [number, number] | ['auto', 'auto'] = range < 1
            ? [min - min * 0.005, max + max * 0.005]
            : ['auto', 'auto'];
        return {
            domain,
            tickFormatter: yAxisFormatter,
            tickCount: 6,
            width: 75,
        };
    }, [yAxisRange, yAxisFormatter]);

    const dashboardTooltipConfig = useMemo(() => ({
        formatter: (value: number) => [`$${value.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`, 'Value'] as [string, string],
        labelFormatter: isIntraday
            ? (label: number) => `${formatMarketTime(label)} ET`
            : isWeekly
            ? (idx: number) => {
                const s = portfolioHistory[idx];
                if (!s) return '';
                return new Date(s.date).toLocaleString('en-US', {
                    month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit',
                    timeZone: 'America/New_York',
                }) + ' ET';
            }
            : undefined,
    }), [isIntraday, isWeekly, portfolioHistory]);

    const handleCancelOrder = async (orderId: number) => {
        try {
            await cancelPendingOrder(orderId);
            setPendingOrders(prev => prev.filter(o => o.id !== orderId));
            showToast('Order cancelled', 'success');
        } catch (err) {
            showToast(getErrorMessage(err), 'error');
        }
    };

    const handleRemoveFromWatchlist = async (sym: string) => {
        try {
            await removeFromWatchlist(sym);
            setWatchlist(prev => prev.filter(w => w.symbol !== sym));
        } catch {
            // Silently fail
        }
    };

    if (loading) {
        return (
            <div className="container dashboard">
                <p className="loading-spinner">Loading...</p>
            </div>
        );
    }

    if (error) {
        return (
            <div className="container dashboard">
                <p className="error">{error}</p>
            </div>
        );
    }

    if (!portfolio) return null;

    const displayPortfolioValue = livePortfolioValue ?? portfolio.totalPortfolioValue;
    // The all-time gain runs to the last close; anything since is shown separately
    const regularValue = portfolioClose?.value ?? displayPortfolioValue;
    const holdingsValue = regularValue - portfolio.cashBalance - portfolio.reservedCash;
    const costBasis = portfolio.holdingsValue - portfolio.totalGainLoss;
    const movedAfterHours = Math.abs(displayPortfolioValue - regularValue) >= 0.005;

    return (
        <div className="container dashboard fade-in">
            {/* Portfolio Value Header */}
            <div className="panel portfolio-header">
                <h2 className="portfolio-value">
                    {formatCurrency(displayPortfolioValue)}
                </h2>
                {portfolio.holdings.length > 0 && (
                    <>
                        <PriceChange from={costBasis} to={holdingsValue} label="All Time" />
                        {movedAfterHours && (
                            <PriceChange from={regularValue} to={displayPortfolioValue}
                                label={portfolioClose?.preMarket ? 'Pre-market' : 'After hours'} />
                        )}
                    </>
                )}
            </div>

            {/* Portfolio History Chart */}
            <div className="panel mt-1">
                <UnifiedChart
                    data={chartData}
                    periods={['1D', '1W', '1M', '3M', '6M', '1Y', '5Y', 'ALL']}
                    selectedPeriod={historyPeriod}
                    onPeriodChange={(p) => setHistoryPeriod(p as HistoryPeriod)}
                    isPositive={chartPositive}
                    xAxisConfig={dashboardXAxisConfig}
                    yAxisConfig={dashboardYAxisConfig}
                    tooltipConfig={dashboardTooltipConfig}
                />
            </div>

            {/* Buying Power */}
            <div className="panel mt-1">
                <div className="buying-power-row">
                    <span className="text-secondary">Buying Power</span>
                    <span className="buying-power-amount">{formatCurrency(portfolio.cashBalance)}</span>
                </div>
            </div>

            {/* Pending Orders */}
            {pendingOrders.length > 0 && (
                <div className="panel mt-1">
                    <h3>Pending Orders</h3>
                    <div className="pending-orders-list">
                        {pendingOrders.map(order => (
                            <div key={order.id} className="pending-order-row">
                                <div className="pending-order-left">
                                    <span className={`trade-history-type ${order.type === 'BUY' ? 'buy' : 'sell'}`}>
                                        {order.type}
                                    </span>
                                    <span className="trade-history-symbol">{order.symbol}</span>
                                    <span className="text-secondary">
                                        {order.amount !== null ? formatDollars(order.amount) : describeShares(order.quantity)}
                                    </span>
                                </div>
                                <div className="pending-order-right">
                                    <span className="text-secondary" style={{ fontSize: '0.8rem' }}>
                                        {formatDate(order.createdAt)}
                                    </span>
                                    <button
                                        className="cancel-order-btn"
                                        onClick={() => handleCancelOrder(order.id)}
                                        title="Cancel order"
                                    >
                                        <X size={14} />
                                    </button>
                                </div>
                            </div>
                        ))}
                    </div>
                </div>
            )}

            {/* Holdings */}
            <div className="panel mt-1">
                <h3>Holdings</h3>
                {portfolio.holdings.length === 0 ? (
                    <p className="text-secondary empty-state">
                        No holdings yet. Search for a stock to start trading!
                    </p>
                ) : (
                    <div className="holdings-list">
                        {portfolio.holdings.map(h => {
                            const currentPrice = livePrices[h.symbol] ?? h.currentPrice;
                            const marketValue = currentPrice * h.quantity;
                            const costBasis = h.averageCost * h.quantity;
                            const gainLoss = marketValue - costBasis;
                            const gainLossPercent = costBasis !== 0 ? (gainLoss / costBasis) * 100 : 0;
                            const gainPositive = gainLoss >= 0;
                            return (
                                <div
                                    key={h.symbol}
                                    className="holding-row"
                                    onClick={() => navigate(`/stock/${h.symbol}`)}
                                >
                                    <div className="holding-left">
                                        <span className="holding-symbol">{h.symbol}</span>
                                        <span className="holding-shares text-secondary">
                                            {describeShares(h.quantity)}
                                        </span>
                                    </div>
                                    <div className="holding-right">
                                        <span className="holding-market-value">
                                            {formatCurrency(marketValue)}
                                        </span>
                                        <span className={`holding-gain ${gainPositive ? 'positive' : 'negative'}`}>
                                            {gainPositive ? '+' : '-'}{formatCurrency(gainLoss)} ({gainPositive ? '+' : '-'}{Math.abs(gainLossPercent).toFixed(2)}%)
                                        </span>
                                    </div>
                                </div>
                            );
                        })}
                    </div>
                )}
            </div>

            {/* Watchlist */}
            <div className="panel mt-1">
                <h3>Watchlist</h3>
                {watchlist.length === 0 ? (
                    <p className="text-secondary empty-state">
                        No stocks in your watchlist. Star a stock to add it!
                    </p>
                ) : (
                    <div className="holdings-list">
                        {watchlist.map(w => {
                            const displayPrice = livePrices[w.symbol] ?? w.currentPrice;
                            return (
                            <div
                                key={w.symbol}
                                className="holding-row"
                                onClick={() => navigate(`/stock/${w.symbol}`)}
                            >
                                <div className="holding-left">
                                    <span className="holding-symbol">{w.symbol}</span>
                                    {displayPrice !== null && (
                                        <span className="holding-shares text-secondary">
                                            ${displayPrice.toFixed(2)}
                                        </span>
                                    )}
                                </div>
                                <div className="holding-right" style={{ flexDirection: 'row', alignItems: 'center', gap: '0.5rem' }}>
                                    <button
                                        className="watchlist-remove-btn"
                                        onClick={(e) => {
                                            e.stopPropagation();
                                            handleRemoveFromWatchlist(w.symbol);
                                        }}
                                        title="Remove from watchlist"
                                    >
                                        <Star size={16} fill="#ffc107" stroke="#ffc107" />
                                    </button>
                                </div>
                            </div>
                            );
                        })}
                    </div>
                )}
            </div>

            {/* Recent Trades */}
            <div className="panel mt-1">
                <h3>Recent Trades</h3>
                {trades.length === 0 ? (
                    <p className="text-secondary empty-state">No trades yet.</p>
                ) : (
                    <div className="trade-history-list">
                        {trades.slice(0, 10).map(t => (
                            <div key={t.id} className="trade-history-item">
                                <div className="trade-history-left">
                                    <span className={`trade-history-type ${t.type === 'BUY' ? 'buy' : 'sell'}`}>
                                        {t.type}
                                    </span>
                                    <span className="trade-history-symbol">{t.symbol}</span>
                                    <span className="text-secondary">
                                        {formatShares(t.quantity)} @ ${t.pricePerShare.toFixed(2)}
                                    </span>
                                </div>
                                <div className="trade-history-right">
                                    <span>{formatCurrency(t.totalCost)}</span>
                                    <span className="text-secondary">{formatDate(t.executedAt)}</span>
                                </div>
                            </div>
                        ))}
                    </div>
                )}
            </div>
        </div>
    );
}
