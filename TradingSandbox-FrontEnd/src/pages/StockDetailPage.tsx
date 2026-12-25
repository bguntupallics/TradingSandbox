import { useState, useEffect, useRef, useMemo } from 'react';
import { useParams, useNavigate } from 'react-router-dom';
import { Star } from 'lucide-react';
import {
    fetchPricesByPeriod,
    fetchPreviousClose,
    fetchCompanyInfo,
    fetchApi,
    addToWatchlist,
    removeFromWatchlist,
    checkWatchlistStatus,
    getErrorMessage,
    recordSearchHistory,
} from '../services/api';
import type { PriceData, TimePeriod, CompanyInfo } from '../services/api';
import { withLiveTrade, type LiveTrade } from '../utils/livePrice';
import UnifiedChart from '../components/UnifiedChart';
import TradePanel from '../components/TradePanel';
import { toETMinutes, toETDate, formatMarketTime, MARKET_OPEN, MARKET_CLOSE, pickCategoryTicks } from '../utils/chartUtils';
import Skeleton, { SkeletonRow, SkeletonBlock } from '../components/Skeleton';
import { useLivePrice } from '../hooks/useLivePrice';

const formatLargeNumber = (num: number): string => {
    if (num >= 1_000_000_000_000) return `$${(num / 1_000_000_000_000).toFixed(2)}T`;
    if (num >= 1_000_000_000) return `$${(num / 1_000_000_000).toFixed(2)}B`;
    if (num >= 1_000_000) return `$${(num / 1_000_000).toFixed(2)}M`;
    return `$${num.toLocaleString()}`;
};

export default function StockDetailPage() {
    const { symbol } = useParams<{ symbol: string }>();
    const navigate = useNavigate();
    const upperSymbol = (symbol || '').toUpperCase();

    const [companyInfo, setCompanyInfo] = useState<CompanyInfo | null>(null);
    const [priceData, setPriceData] = useState<PriceData[]>([]);
    const [selectedPeriod, setSelectedPeriod] = useState<TimePeriod>('1D');
    const [latestTrade, setLatestTrade] = useState<LiveTrade | null>(null);
    const [loading, setLoading] = useState(true);
    const [chartLoading, setChartLoading] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [isWatching, setIsWatching] = useState(false);
    const [watchlistLoading, setWatchlistLoading] = useState(false);
    const requestIdRef = useRef(0);

    // Live price via WebSocket
    const liveSymbol = useMemo(() => (loading ? null : upperSymbol), [loading, upperSymbol]);
    const latestPrice = latestTrade?.price ?? null;
    const { price: livePrice, timestamp: liveTimestamp } = useLivePrice(liveSymbol, latestPrice);

    useEffect(() => {
        if (livePrice !== null && liveTimestamp !== null) {
            setLatestTrade({ price: livePrice, timestamp: liveTimestamp });
        }
    }, [livePrice, liveTimestamp]);

    // Close before the day of the latest trade. On a weekend that trade is Friday's,
    // so the page keeps showing Friday's change.
    const [previousClose, setPreviousClose] = useState<number | null>(null);
    const tradeDate = !loading && latestTrade ? toETDate(latestTrade.timestamp) : null;
    useEffect(() => {
        setPreviousClose(null);
        if (!upperSymbol || !tradeDate) return;
        let current = true;
        fetchPreviousClose(upperSymbol, tradeDate)
            .then((close) => { if (current) setPreviousClose(close); })
            .catch(() => {});
        return () => { current = false; };
    }, [upperSymbol, tradeDate]);

    // Initial data fetch
    useEffect(() => {
        if (!upperSymbol) {
            navigate('/search');
            return;
        }

        setLoading(true);
        setError(null);

        Promise.all([
            fetchCompanyInfo(upperSymbol),
            fetchPricesByPeriod(upperSymbol, selectedPeriod),
            checkWatchlistStatus(upperSymbol),
            fetchApi<LiveTrade>(`/api/prices/${upperSymbol}/latest-trade`).catch(
                () => null
            ),
        ])
            .then(([info, prices, watching, trade]) => {
                setCompanyInfo(info);
                setPriceData(prices);
                setIsWatching(watching);

                if (trade) {
                    setLatestTrade(trade);
                } else if (prices.length > 0) {
                    const last = prices[prices.length - 1];
                    setLatestTrade({ price: last.closingPrice, timestamp: last.timestamp });
                }

                recordSearchHistory(upperSymbol).catch(() => {});
            })
            .catch((err) => {
                setError(getErrorMessage(err));
            })
            .finally(() => setLoading(false));
    }, [upperSymbol]);

    // Refetch chart when period changes
    useEffect(() => {
        if (!upperSymbol || loading) return;

        const requestId = ++requestIdRef.current;
        setChartLoading(true);

        fetchPricesByPeriod(upperSymbol, selectedPeriod)
            .then((prices) => {
                if (requestId !== requestIdRef.current) return;
                setPriceData(prices);
            })
            .catch(() => {
                if (requestId !== requestIdRef.current) return;
                setPriceData([]);
            })
            .finally(() => {
                if (requestId === requestIdRef.current) {
                    setChartLoading(false);
                }
            });
    }, [selectedPeriod]);

    // While 1D or 1W is open, pick up new bars every minute. In between, live trades
    // move the end of the line.
    useEffect(() => {
        if (!upperSymbol || loading || (selectedPeriod !== '1D' && selectedPeriod !== '1W')) return;
        const timer = setInterval(() => {
            const requestId = requestIdRef.current;
            fetchPricesByPeriod(upperSymbol, selectedPeriod)
                .then((prices) => {
                    // Keep what's shown if the refresh failed or the chart has moved on
                    if (prices.length > 0 && requestId === requestIdRef.current) setPriceData(prices);
                })
                .catch(() => {});
        }, 60_000);
        return () => clearInterval(timer);
    }, [upperSymbol, selectedPeriod, loading]);

    const handleToggleWatchlist = async () => {
        setWatchlistLoading(true);
        try {
            if (isWatching) {
                await removeFromWatchlist(upperSymbol);
                setIsWatching(false);
            } else {
                await addToWatchlist(upperSymbol);
                setIsWatching(true);
            }
        } catch {
            // Silently fail
        } finally {
            setWatchlistLoading(false);
        }
    };

    const chartData = useMemo(() => {
        // 1D shows regular hours only
        const bars = selectedPeriod === '1D'
            ? priceData.filter(d => {
                const minutes = toETMinutes(d.timestamp);
                return minutes >= MARKET_OPEN && minutes <= MARKET_CLOSE;
            })
            : priceData;
        return withLiveTrade(bars, latestTrade, selectedPeriod);
    }, [priceData, latestTrade, selectedPeriod]);

    // What the change is measured from: the previous close on 1D, otherwise the
    // start of the period. Null while unknown.
    const basePrice = selectedPeriod === '1D' ? previousClose : priceData[0]?.closingPrice ?? null;

    // Transform chartData → { x, y }[]
    const isIntraday = selectedPeriod === '1D';
    const chartPoints = useMemo(() => {
        if (isIntraday) {
            return chartData.map(d => ({ x: toETMinutes(d.timestamp) as string | number, y: d.closingPrice }));
        }
        return chartData.map(d => ({ x: d.dateLabel as string | number, y: d.closingPrice }));
    }, [chartData, isIntraday]);

    const chartXAxisConfig = useMemo(() => {
        if (isIntraday) {
            return {
                type: 'number' as const,
                domain: [MARKET_OPEN, MARKET_CLOSE] as [number, number],
                ticks: [600, 720, 840, 960],
                tickFormatter: formatMarketTime,
                interval: 0 as number,
                allowDataOverflow: true,
            };
        }
        return {
            type: 'category' as const,
            ticks: pickCategoryTicks(chartPoints) as (number | string)[],
            interval: 0 as number,
        };
    }, [isIntraday, chartPoints]);

    const chartYAxisConfig = useMemo(() => {
        const prices = chartData.map(d => d.closingPrice);
        if (basePrice !== null) prices.push(basePrice); // keep the dashed line in view
        const minPrice = prices.length > 0 ? Math.min(...prices) : 0;
        const maxPrice = prices.length > 0 ? Math.max(...prices) : 0;
        const range = maxPrice - minPrice;
        const pricePadding = (range * 0.05) || 1;
        return {
            domain: [
                Math.floor((minPrice - pricePadding) * 100) / 100,
                Math.ceil((maxPrice + pricePadding) * 100) / 100,
            ] as [number, number],
            tickFormatter: (price: number) => `$${price.toFixed(2)}`,
            tickCount: 6,
            width: 70,
        };
    }, [chartData, basePrice]);

    const chartTooltipConfig = useMemo(() => ({
        formatter: (value: number) => [`$${value.toFixed(2)}`, 'Price'] as [string, string],
        labelFormatter: isIntraday
            ? (label: number) => `${formatMarketTime(label)} ET`
            : (label: string | number) => `${label}`,
    }), [isIntraday]);

    const priceChange = latestPrice !== null && basePrice !== null ? latestPrice - basePrice : 0;
    const chartIsPositive = priceChange >= 0;

    const handleTradeComplete = () => {
        // Refetch latest price
        fetchApi<LiveTrade>(
            `/api/prices/${upperSymbol}/latest-trade`
        )
            .then(setLatestTrade)
            .catch(() => {});
    };

    if (loading) {
        return (
            <div className="container dashboard fade-in">
                <div style={{ display: 'flex', alignItems: 'center', gap: '0.75rem', marginBottom: '1rem' }}>
                    <Skeleton width="120px" height="2rem" />
                    <Skeleton width="200px" height="1.25rem" />
                </div>
                <div className="panel" style={{ marginBottom: '1rem' }}>
                    <Skeleton width="140px" height="2.25rem" />
                    <Skeleton width="100px" height="1rem" style={{ marginTop: '0.5rem' }} />
                </div>
                <SkeletonBlock height="240px" />
                <div className="panel" style={{ marginTop: '1rem' }}>
                    <SkeletonRow lines={4} />
                </div>
            </div>
        );
    }

    if (error) {
        return (
            <div className="container dashboard fade-in">
                <h1>{upperSymbol}</h1>
                <p className="error">{error}</p>
            </div>
        );
    }

    const isPositive = priceChange >= 0;
    const percentChange = basePrice ? (priceChange / basePrice) * 100 : 0;

    return (
        <div className="container dashboard fade-in">
            {/* Header */}
            <div
                style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    marginBottom: '0.5rem',
                }}
            >
                <div>
                    <h1 style={{ marginBottom: '0.125rem' }}>
                        {upperSymbol}
                        {companyInfo?.name && (
                            <span className="stock-name">
                                {' '}
                                - {companyInfo.name}
                            </span>
                        )}
                    </h1>
                    {companyInfo?.sector && (
                        <span
                            className="text-secondary"
                            style={{ fontSize: '0.85rem' }}
                        >
                            {companyInfo.sector}
                            {companyInfo.industry
                                ? ` / ${companyInfo.industry}`
                                : ''}
                        </span>
                    )}
                </div>
                <button
                    onClick={handleToggleWatchlist}
                    disabled={watchlistLoading}
                    style={{
                        background: 'none',
                        border: 'none',
                        cursor: watchlistLoading ? 'not-allowed' : 'pointer',
                        padding: '0.5rem',
                        borderRadius: 'var(--radius-sm)',
                        transition: 'background-color var(--transition)',
                        display: 'flex',
                        alignItems: 'center',
                    }}
                    title={
                        isWatching
                            ? 'Remove from watchlist'
                            : 'Add to watchlist'
                    }
                >
                    <Star
                        size={24}
                        fill={isWatching ? '#ffc107' : 'none'}
                        stroke={isWatching ? '#ffc107' : 'var(--text-secondary)'}
                    />
                </button>
            </div>

            {/* Current Price */}
            {latestPrice !== null && (
                <div className="panel" style={{ marginBottom: '0.5rem' }}>
                    <h2
                        className="portfolio-value"
                        style={{ marginBottom: '0.25rem' }}
                    >
                        ${latestPrice.toFixed(2)}
                    </h2>
                    <span
                        className={`portfolio-gain ${isPositive ? 'positive' : 'negative'}`}
                    >
                        {basePrice === null
                            ? '\u00a0'
                            : `${isPositive ? '+' : '-'}$${Math.abs(priceChange).toFixed(2)} (${isPositive ? '+' : ''}${percentChange.toFixed(2)}%)`}
                    </span>
                </div>
            )}

            {/* Chart */}
            <UnifiedChart
                data={chartPoints}
                periods={['1D', '1W', '1M', '3M', '6M', '1Y', '5Y']}
                selectedPeriod={selectedPeriod}
                onPeriodChange={(p) => setSelectedPeriod(p as TimePeriod)}
                loading={chartLoading}
                xAxisConfig={chartXAxisConfig}
                yAxisConfig={chartYAxisConfig}
                tooltipConfig={chartTooltipConfig}
                referenceLine={basePrice ?? undefined}
                isPositive={chartIsPositive}
                emptyMessage={isIntraday ? 'No regular-hours trades yet today.' : undefined}
            />

            {/* Trade Panel */}
            {latestPrice !== null && (
                <TradePanel
                    symbol={upperSymbol}
                    latestPrice={latestPrice}
                    onTradeComplete={handleTradeComplete}
                />
            )}

            {/* Key Stats */}
            {companyInfo && (
                <div className="panel mt-1">
                    <h3>Key Stats</h3>
                    <div className="stats-grid">
                        {companyInfo.marketCap != null && (
                            <div className="account-row" style={{ borderBottom: 'none', padding: '0.25rem 0' }}>
                                <span className="account-label">Market Cap</span>
                                <span className="account-value">
                                    {formatLargeNumber(companyInfo.marketCap)}
                                </span>
                            </div>
                        )}
                        {companyInfo.peRatio != null && (
                            <div className="account-row" style={{ borderBottom: 'none', padding: '0.25rem 0' }}>
                                <span className="account-label">P/E Ratio</span>
                                <span className="account-value">
                                    {companyInfo.peRatio.toFixed(2)}
                                </span>
                            </div>
                        )}
                        {companyInfo.eps != null && (
                            <div className="account-row" style={{ borderBottom: 'none', padding: '0.25rem 0' }}>
                                <span className="account-label">EPS</span>
                                <span className="account-value">
                                    ${companyInfo.eps.toFixed(2)}
                                </span>
                            </div>
                        )}
                        {companyInfo.dividendYield != null && (
                            <div className="account-row" style={{ borderBottom: 'none', padding: '0.25rem 0' }}>
                                <span className="account-label">Div Yield</span>
                                <span className="account-value">
                                    {(companyInfo.dividendYield * 100).toFixed(2)}%
                                </span>
                            </div>
                        )}
                        {companyInfo.high52w != null && (
                            <div className="account-row" style={{ borderBottom: 'none', padding: '0.25rem 0' }}>
                                <span className="account-label">52W High</span>
                                <span className="account-value">
                                    ${companyInfo.high52w.toFixed(2)}
                                </span>
                            </div>
                        )}
                        {companyInfo.low52w != null && (
                            <div className="account-row" style={{ borderBottom: 'none', padding: '0.25rem 0' }}>
                                <span className="account-label">52W Low</span>
                                <span className="account-value">
                                    ${companyInfo.low52w.toFixed(2)}
                                </span>
                            </div>
                        )}
                        {companyInfo.beta != null && (
                            <div className="account-row" style={{ borderBottom: 'none', padding: '0.25rem 0' }}>
                                <span className="account-label">Beta</span>
                                <span className="account-value">
                                    {companyInfo.beta.toFixed(2)}
                                </span>
                            </div>
                        )}
                        {companyInfo.avgVolume != null && (
                            <div className="account-row" style={{ borderBottom: 'none', padding: '0.25rem 0' }}>
                                <span className="account-label">Avg Volume</span>
                                <span className="account-value">
                                    {companyInfo.avgVolume.toLocaleString()}
                                </span>
                            </div>
                        )}
                    </div>
                </div>
            )}

            {/* Company Description */}
            {companyInfo?.description && (
                <div className="panel mt-1">
                    <h3>About</h3>
                    <p
                        className="text-secondary"
                        style={{
                            fontSize: '0.875rem',
                            lineHeight: '1.6',
                            marginTop: '0.5rem',
                        }}
                    >
                        {companyInfo.description}
                    </p>
                </div>
            )}
        </div>
    );
}
