import { useState, useEffect, useRef, useMemo } from 'react';
import { useParams, useNavigate } from 'react-router-dom';
import { Star } from 'lucide-react';
import {
    fetchPricesByPeriod,
    fetchStockDay,
    fetchCompanyInfo,
    fetchApi,
    addToWatchlist,
    removeFromWatchlist,
    checkWatchlistStatus,
    getErrorMessage,
    recordSearchHistory,
} from '../services/api';
import type { PriceData, StockDay, TimePeriod, CompanyInfo } from '../services/api';
import { regularHoursOnly, splitAfterHours, withLiveTrade, type LiveTrade } from '../utils/livePrice';
import UnifiedChart from '../components/UnifiedChart';
import TradePanel from '../components/TradePanel';
import { toETMinutes, toETDate, formatMarketTime, MARKET_OPEN, MARKET_CLOSE, pickCategoryTicks, sessionTicks } from '../utils/chartUtils';
import Skeleton, { SkeletonRow, SkeletonBlock } from '../components/Skeleton';
import { useLivePrice } from '../hooks/useLivePrice';

const formatLargeNumber = (num: number): string => {
    if (num >= 1_000_000_000_000) return `$${(num / 1_000_000_000_000).toFixed(2)}T`;
    if (num >= 1_000_000_000) return `$${(num / 1_000_000_000).toFixed(2)}B`;
    if (num >= 1_000_000) return `$${(num / 1_000_000).toFixed(2)}M`;
    return `$${num.toLocaleString()}`;
};

const PERIOD_LABELS: Record<Exclude<TimePeriod, '1D' | 'ALL'>, string> = {
    '1W': 'Past week',
    '1M': 'Past month',
    '3M': 'Past 3 months',
    '6M': 'Past 6 months',
    '1Y': 'Past year',
    '5Y': 'Past 5 years',
};

function PriceChange({ from, to, label }: { from: number; to: number; label: string }) {
    const change = to - from;
    const sign = change >= 0 ? '+' : '-';
    const format = (n: number) =>
        Math.abs(n).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
    return (
        <div className={`portfolio-gain ${change >= 0 ? 'positive' : 'negative'}`}>
            {sign}${format(change)} ({sign}{format((change / from) * 100)}%){' '}
            <span className="text-secondary">{label}</span>
        </div>
    );
}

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

    // Closing prices and hours for the day of the latest trade. On a weekend that trade
    // is Friday's, so the page keeps showing Friday's change.
    const [stockDay, setStockDay] = useState<StockDay | null>(null);
    const tradeDate = !loading && latestTrade ? toETDate(latestTrade.timestamp) : null;
    useEffect(() => {
        setStockDay(null);
        if (!upperSymbol || !tradeDate) return;
        let current = true;
        const load = () => {
            fetchStockDay(upperSymbol, tradeDate)
                .then((day) => {
                    if (!current) return;
                    setStockDay(day);
                    // The official close comes out about 20 minutes after the bell
                    if (day.hours && day.close === null) {
                        const wait = new Date(day.hours.close).getTime() + 21 * 60_000 - Date.now();
                        timer = setTimeout(load, Math.max(wait, 60_000));
                    }
                })
                .catch(() => {});
        };
        let timer: ReturnType<typeof setTimeout> | undefined;
        load();
        return () => {
            current = false;
            clearTimeout(timer);
        };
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

    const bars = useMemo(
        () => regularHoursOnly(priceData, selectedPeriod, stockDay),
        [priceData, selectedPeriod, stockDay],
    );
    const split = useMemo(() => {
        if (!latestTrade) return null;
        const lastBar = selectedPeriod === '1D' ? bars[bars.length - 1]?.closingPrice ?? null : null;
        return splitAfterHours(latestTrade, stockDay, lastBar);
    }, [latestTrade, stockDay, bars, selectedPeriod]);
    const chartData = useMemo(
        () => withLiveTrade(bars, split?.regular ?? null, selectedPeriod),
        [bars, split, selectedPeriod],
    );

    // What the change is measured from: the previous close on 1D, otherwise the
    // start of the period. Null while unknown.
    const basePrice = selectedPeriod === '1D' ? stockDay?.previousClose ?? null : bars[0]?.closingPrice ?? null;
    const closeMinutes = stockDay?.hours ? toETMinutes(stockDay.hours.close) : MARKET_CLOSE;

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
                domain: [MARKET_OPEN, closeMinutes] as [number, number],
                ticks: sessionTicks(closeMinutes, closeMinutes < MARKET_CLOSE ? 60 : 120, 600),
                tickFormatter: formatMarketTime,
                interval: 0 as number,
                allowDataOverflow: true,
            };
        }
        // 5Y and ALL are labelled "Dec 12, 1980"; shorten that to a year, or a month if it's recent
        const years = Number(String(chartPoints[chartPoints.length - 1]?.x).slice(-4)) -
            Number(String(chartPoints[0]?.x).slice(-4));
        return {
            type: 'category' as const,
            ticks: pickCategoryTicks(chartPoints) as (number | string)[],
            tickFormatter: selectedPeriod === '5Y' || selectedPeriod === 'ALL'
                ? (label: string) => years > 5 ? label.slice(-4) : `${label.slice(0, 3)} ${label.slice(-4)}`
                : undefined,
            interval: 0 as number,
        };
    }, [isIntraday, chartPoints, closeMinutes, selectedPeriod]);

    const chartYAxisConfig = useMemo(() => {
        const prices = chartData.map(d => d.closingPrice);
        if (basePrice !== null) prices.push(basePrice); // keep the dashed line in view
        const minPrice = prices.length > 0 ? Math.min(...prices) : 0;
        const maxPrice = prices.length > 0 ? Math.max(...prices) : 0;
        const range = maxPrice - minPrice;
        const pricePadding = (range * 0.05) || 1;
        return {
            domain: [
                Math.max(0, Math.floor((minPrice - pricePadding) * 100) / 100),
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

    const priceChange = split && basePrice !== null ? split.regular.price - basePrice : 0;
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

    const periodLabel = () => {
        if (selectedPeriod === 'ALL') return `Since ${bars[0].dateLabel}`;
        if (selectedPeriod !== '1D') return PERIOD_LABELS[selectedPeriod];
        if (!split || !tradeDate) return '';
        if (stockDay?.hours && new Date(split.regular.timestamp) < new Date(stockDay.hours.open)) return 'Pre-market';
        if (tradeDate === toETDate(new Date().toISOString())) return 'Today';
        return new Date(split.regular.timestamp).toLocaleDateString('en-US', {
            timeZone: 'America/New_York', weekday: 'short', month: 'short', day: 'numeric',
        });
    };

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
                        ${(split?.afterHours ?? split?.regular.price ?? latestPrice).toFixed(2)}
                    </h2>
                    {split && basePrice ? (
                        <PriceChange from={basePrice} to={split.regular.price} label={periodLabel()} />
                    ) : (
                        <span className="portfolio-gain">{'\u00a0'}</span>
                    )}
                    {split && split.afterHours !== null && (
                        <PriceChange from={split.regular.price} to={split.afterHours} label="After hours" />
                    )}
                </div>
            )}

            {/* Chart */}
            <UnifiedChart
                data={chartPoints}
                periods={['1D', '1W', '1M', '3M', '6M', '1Y', '5Y', 'ALL']}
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
