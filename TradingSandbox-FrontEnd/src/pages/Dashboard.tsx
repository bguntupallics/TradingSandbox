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
import {
    AreaChart,
    Area,
    XAxis,
    YAxis,
    Tooltip,
    ResponsiveContainer,
} from 'recharts';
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

// Convert a timestamp to minutes since midnight in ET
const toETMinutes = (dateStr: string): number => {
    const d = new Date(dateStr);
    const etTime = d.toLocaleTimeString('en-US', {
        timeZone: 'America/New_York',
        hour12: false,
        hour: '2-digit',
        minute: '2-digit',
    });
    const [h, m] = etTime.split(':').map(Number);
    return h * 60 + m;
};

// Format minutes since midnight as a time label
const formatMarketTime = (minutes: number): string => {
    const h = Math.floor(minutes / 60);
    const m = minutes % 60;
    const period = h >= 12 ? 'PM' : 'AM';
    const h12 = h > 12 ? h - 12 : h === 0 ? 12 : h;
    if (m === 0) return `${h12} ${period}`;
    return `${h12}:${m.toString().padStart(2, '0')} ${period}`;
};

const MARKET_OPEN = 9 * 60 + 30;  // 9:30 AM ET = 570
const MARKET_CLOSE = 16 * 60;      // 4:00 PM ET = 960
const MARKET_TICKS = [570, 600, 630, 660, 690, 720, 750, 780, 810, 840, 870, 900, 930, 960];

// Build a Y-axis formatter that adapts precision to the visible data range
const buildYAxisFormatter = (data: { value: number }[]): ((v: number) => string) => {
    if (data.length === 0) return (v) => `$${v.toFixed(0)}`;
    const values = data.map(d => d.value);
    const min = Math.min(...values);
    const max = Math.max(...values);
    const range = max - min;

    return (v: number): string => {
        if (v >= 1_000_000) {
            const decimals = range < 10_000 ? 3 : range < 100_000 ? 2 : 1;
            return `$${(v / 1_000_000).toFixed(decimals)}M`;
        }
        if (v >= 1_000) {
            const decimals = range < 500 ? 2 : range < 5_000 ? 1 : 0;
            return `$${(v / 1_000).toFixed(decimals)}k`;
        }
        return `$${v.toFixed(0)}`;
    };
};

// Format timestamp string for 1W hourly chart tick labels
const formatWeeklyTime = (timestamp: string, spansYears: boolean): string => {
    const d = new Date(timestamp);
    if (spansYears) {
        return d.toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric', year: '2-digit', timeZone: 'America/New_York' });
    }
    return d.toLocaleDateString('en-US', { weekday: 'short', timeZone: 'America/New_York' });
};

// Format timestamp string for 1W tooltip
const formatWeeklyTooltip = (timestamp: string): string => {
    const d = new Date(timestamp);
    return d.toLocaleString('en-US', {
        weekday: 'short',
        month: 'short',
        day: 'numeric',
        hour: 'numeric',
        minute: '2-digit',
        timeZone: 'America/New_York',
    }) + ' ET';
};

export default function Dashboard() {
    const [portfolio, setPortfolio] = useState<PortfolioData | null>(null);
    const [trades, setTrades] = useState<TradeHistoryItem[]>([]);
    const [pendingOrders, setPendingOrders] = useState<PendingOrder[]>([]);
    const [watchlist, setWatchlist] = useState<WatchlistItem[]>([]);
    const [historyPeriod, setHistoryPeriod] = useState<HistoryPeriod>('1D');
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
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

    // Switch to cached data instantly when period changes
    useEffect(() => {
        if (loading) return;
        const cached = historyCache.current[historyPeriod];
        if (cached) {
            setPortfolioHistory(cached);
        } else {
            fetchPortfolioHistory(HISTORY_DAYS[historyPeriod])
                .then(data => {
                    historyCache.current[historyPeriod] = data;
                    setPortfolioHistory(data);
                })
                .catch(() => {});
        }
    }, [historyPeriod]);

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

    const livePrices = useLivePrices(liveSymbols, initialPrices);

    // Compute live portfolio value from WebSocket prices
    // Must be before early returns to satisfy Rules of Hooks
    const livePortfolioValue = useMemo(() => {
        if (!portfolio) return null;
        let holdingsVal = 0;
        portfolio.holdings.forEach(h => {
            const price = livePrices[h.symbol] ?? h.currentPrice;
            holdingsVal += price * h.quantity;
        });
        return holdingsVal + portfolio.cashBalance;
    }, [portfolio, livePrices]);

    // Portfolio chart data — always show chart, flat line if no history
    const isIntraday = historyPeriod === '1D';
    const isWeekly = historyPeriod === '1W';

    // Check if the history data spans a year boundary (e.g. Dec → Jan).
    const spansYears = useMemo(() => {
        if (portfolioHistory.length < 2) return false;
        const firstYear = new Date(portfolioHistory[0].date).getFullYear();
        const lastYear = new Date(portfolioHistory[portfolioHistory.length - 1].date).getFullYear();
        return firstYear !== lastYear;
    }, [portfolioHistory]);

    const chartData = useMemo(() => {
        const totalValue = portfolio?.totalPortfolioValue ?? 0;

        if (portfolioHistory.length === 0) {
            if (isIntraday) {
                return [
                    { date: MARKET_OPEN as string | number, value: totalValue },
                    { date: MARKET_CLOSE as string | number, value: totalValue },
                ];
            }
            return [
                { date: 'Start' as string | number, value: totalValue },
                { date: 'Now' as string | number, value: totalValue },
            ];
        }

        if (isIntraday) {
            const data: { date: string | number; value: number }[] = portfolioHistory.map(s => ({
                date: toETMinutes(s.date),
                value: s.totalValue,
            }));

            // Append/update a live point from WebSocket prices
            if (livePortfolioValue !== null) {
                const nowMinutes = toETMinutes(new Date().toISOString());
                const lastPoint = data[data.length - 1];
                if (lastPoint && lastPoint.date === nowMinutes) {
                    lastPoint.value = livePortfolioValue;
                } else {
                    data.push({ date: nowMinutes, value: livePortfolioValue });
                }
            }

            return data;
        }

        if (isWeekly) {
            // 1W uses hourly bar data — category axis (skips weekend gaps)
            return portfolioHistory.map(s => ({
                date: s.date as string | number,
                value: s.totalValue,
            }));
        }

        const dateOpts: Intl.DateTimeFormatOptions = spansYears
            ? { month: 'short', day: 'numeric', year: '2-digit' }
            : { month: 'short', day: 'numeric' };
        return portfolioHistory.map(s => ({
            date: new Date(s.date).toLocaleDateString('en-US', dateOpts) as string | number,
            value: s.totalValue,
        }));
    }, [portfolioHistory, historyPeriod, livePortfolioValue, portfolio, isIntraday, isWeekly, spansYears]);

    // Compute tick positions for 1W — first timestamp of each trading day
    const weeklyTicks = useMemo(() => {
        if (!isWeekly || portfolioHistory.length === 0) return undefined;
        const seen = new Set<string>();
        const ticks: string[] = [];
        for (const s of portfolioHistory) {
            const d = new Date(s.date);
            const dayKey = d.toLocaleDateString('en-US', { timeZone: 'America/New_York', year: 'numeric', month: '2-digit', day: '2-digit' });
            if (!seen.has(dayKey)) {
                seen.add(dayKey);
                ticks.push(s.date);
            }
        }
        return ticks;
    }, [portfolioHistory, isWeekly]);

    const chartPositive = chartData.length >= 2
        ? chartData[chartData.length - 1].value >= chartData[0].value
        : true;

    const yAxisFormatter = useMemo(() => buildYAxisFormatter(chartData), [chartData]);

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
    const liveHoldingsValue = displayPortfolioValue - portfolio.cashBalance;
    const totalCostBasis = portfolio.holdingsValue - portfolio.totalGainLoss;
    const totalGainLoss = totalCostBasis !== 0 ? liveHoldingsValue - totalCostBasis : 0;
    const totalGainLossPercent = totalCostBasis !== 0
        ? (totalGainLoss / totalCostBasis) * 100
        : 0;
    const isPositive = totalGainLoss >= 0;

    return (
        <div className="container dashboard fade-in">
            {/* Portfolio Value Header */}
            <div className="panel portfolio-header">
                <span className="text-secondary">Total Portfolio Value</span>
                <h2 className="portfolio-value">
                    {formatCurrency(displayPortfolioValue)}
                </h2>
                {portfolio.holdings.length > 0 && (
                    <span className={`portfolio-gain ${isPositive ? 'positive' : 'negative'}`}>
                        {isPositive ? '+' : '-'}{formatCurrency(totalGainLoss)} ({isPositive ? '+' : '-'}{Math.abs(totalGainLossPercent).toFixed(2)}%) All Time
                    </span>
                )}
            </div>

            {/* Portfolio History Chart */}
            <div className="panel mt-1">
                    <div className="chart-header">
                        <h3 style={{ margin: 0 }}>Portfolio History</h3>
                        <div className="time-period-selector" style={{ margin: 0 }}>
                            {(['1D', '1W', '1M', '3M', '6M', '1Y', '5Y', 'ALL'] as HistoryPeriod[]).map(p => (
                                <button
                                    key={p}
                                    className={`period-btn ${historyPeriod === p ? 'active' : ''}`}
                                    onClick={() => setHistoryPeriod(p)}
                                >
                                    {p}
                                </button>
                            ))}
                        </div>
                    </div>
                    <ResponsiveContainer width="100%" height={350}>
                        <AreaChart data={chartData} margin={{ top: 5, right: 10, bottom: 10, left: 5 }}>
                            <defs>
                                <linearGradient id="portfolioGradient" x1="0" y1="0" x2="0" y2="1">
                                    <stop offset="5%" stopColor={chartPositive ? '#4caf50' : '#f44336'} stopOpacity={0.3} />
                                    <stop offset="95%" stopColor={chartPositive ? '#4caf50' : '#f44336'} stopOpacity={0} />
                                </linearGradient>
                            </defs>
                            <XAxis
                                dataKey="date"
                                type={isIntraday ? 'number' : 'category'}
                                domain={isIntraday ? [MARKET_OPEN, MARKET_CLOSE] : undefined}
                                ticks={isIntraday ? MARKET_TICKS : isWeekly ? weeklyTicks : undefined}
                                tickFormatter={isIntraday ? formatMarketTime : isWeekly ? (ts: string) => formatWeeklyTime(ts, spansYears) : undefined}
                                allowDataOverflow={isIntraday}
                                tick={{ fill: 'var(--text-secondary)', fontSize: 11 }}
                                axisLine={false}
                                tickLine={false}
                                tickMargin={8}
                                interval={isIntraday ? 'preserveStartEnd' : isWeekly ? 0 : Math.max(0, Math.ceil(chartData.length / 7) - 1)}
                            />
                            <YAxis
                                tick={{ fill: 'var(--text-secondary)', fontSize: 11 }}
                                axisLine={false}
                                tickLine={false}
                                tickMargin={6}
                                width={75}
                                tickFormatter={yAxisFormatter}
                                domain={['auto', 'auto']}
                                tickCount={6}
                            />
                            <Tooltip
                                contentStyle={{
                                    backgroundColor: 'var(--bg-panel)',
                                    border: '1px solid var(--input-border)',
                                    borderRadius: '0.5rem',
                                    fontSize: '0.85rem',
                                }}
                                formatter={(value: number) => [`$${value.toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`, 'Value']}
                                labelFormatter={isIntraday
                                    ? (label: number) => `${formatMarketTime(label)} ET`
                                    : isWeekly
                                    ? (label: string) => formatWeeklyTooltip(label)
                                    : undefined}
                            />
                            <Area
                                type="monotone"
                                dataKey="value"
                                stroke={chartPositive ? '#4caf50' : '#f44336'}
                                strokeWidth={2}
                                fill="url(#portfolioGradient)"
                                isAnimationActive={false}
                            />
                        </AreaChart>
                    </ResponsiveContainer>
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
                                        {order.quantity.toFixed(2)} shares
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
                                            {h.quantity.toFixed(2)} share{h.quantity !== 1 ? 's' : ''}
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
                                        {t.quantity.toFixed(2)} @ ${t.pricePerShare.toFixed(2)}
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
