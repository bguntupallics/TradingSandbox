import { useState, useEffect, useRef, useMemo } from 'react';
import { useParams, useNavigate } from 'react-router-dom';
import { Star } from 'lucide-react';
import {
    fetchPricesByPeriod,
    fetchCompanyInfo,
    fetchApi,
    addToWatchlist,
    removeFromWatchlist,
    checkWatchlistStatus,
    getErrorMessage,
    recordSearchHistory,
} from '../services/api';
import type { PriceData, TimePeriod, CompanyInfo } from '../services/api';
import UnifiedChart from '../components/UnifiedChart';
import TradePanel from '../components/TradePanel';
import { toETMinutes, formatMarketTime, MARKET_OPEN, MARKET_CLOSE, pickCategoryTicks } from '../utils/chartUtils';
import Skeleton, { SkeletonRow, SkeletonBlock } from '../components/Skeleton';
import { useLivePrice } from '../hooks/useLivePrice';
interface TradeResponse {
    symbol: string;
    price: number;
}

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
    const [latestPrice, setLatestPrice] = useState<number | null>(null);
    const [priceChange, setPriceChange] = useState<number>(0);
    const [loading, setLoading] = useState(true);
    const [chartLoading, setChartLoading] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [isWatching, setIsWatching] = useState(false);
    const [watchlistLoading, setWatchlistLoading] = useState(false);
    const requestIdRef = useRef(0);

    // Live price via WebSocket
    const liveSymbol = useMemo(() => (loading ? null : upperSymbol), [loading, upperSymbol]);
    const { price: livePrice } = useLivePrice(liveSymbol, latestPrice);

    useEffect(() => {
        if (livePrice !== null) {
            setLatestPrice(livePrice);
        }
    }, [livePrice]);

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
            fetchApi<TradeResponse>(`/api/prices/${upperSymbol}/latest-trade`).catch(
                () => null
            ),
        ])
            .then(([info, prices, watching, trade]) => {
                setCompanyInfo(info);
                setPriceData(prices);
                setIsWatching(watching);

                if (trade) {
                    setLatestPrice(trade.price);
                } else if (prices.length > 0) {
                    setLatestPrice(prices[prices.length - 1].closingPrice);
                }

                if (prices.length >= 2) {
                    setPriceChange(
                        prices[prices.length - 1].closingPrice -
                            prices[0].closingPrice
                    );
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
                if (prices.length >= 2) {
                    setPriceChange(
                        prices[prices.length - 1].closingPrice -
                            prices[0].closingPrice
                    );
                }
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

    // Transform priceData → { x, y }[]
    const isIntraday = selectedPeriod === '1D';
    const chartPoints = useMemo(() => {
        if (isIntraday) {
            return priceData.map(d => ({ x: toETMinutes(d.timestamp) as string | number, y: d.closingPrice }));
        }
        return priceData.map(d => ({ x: d.dateLabel as string | number, y: d.closingPrice }));
    }, [priceData, isIntraday]);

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
        const prices = priceData.map(d => d.closingPrice);
        const minPrice = prices.length > 0 ? Math.min(...prices) : 0;
        const maxPrice = prices.length > 0 ? Math.max(...prices) : 0;
        const range = maxPrice - minPrice;
        const mid = (minPrice + maxPrice) / 2;
        // 1D: 0.5% padding to stretch small intraday moves; other periods: 0.1%
        const minPadding = mid * (isIntraday ? 0.005 : 0.001);
        const pricePadding = Math.max(range * 0.05, minPadding) || 1;
        return {
            domain: [
                Math.floor((minPrice - pricePadding) * 100) / 100,
                Math.ceil((maxPrice + pricePadding) * 100) / 100,
            ] as [number, number],
            tickFormatter: (price: number) => `$${price.toFixed(2)}`,
            tickCount: 6,
            width: 70,
        };
    }, [priceData]);

    const chartTooltipConfig = useMemo(() => ({
        formatter: (value: number) => [`$${value.toFixed(2)}`, 'Price'] as [string, string],
        labelFormatter: isIntraday
            ? (label: number) => `${formatMarketTime(label)} ET`
            : (label: any) => `${label}`,
    }), [isIntraday]);

    const firstPrice = priceData.length ? priceData[0].closingPrice : undefined;
    const chartIsPositive = priceChange >= 0;

    const handleTradeComplete = () => {
        // Refetch latest price
        fetchApi<TradeResponse>(
            `/api/prices/${upperSymbol}/latest-trade`
        )
            .then((trade) => setLatestPrice(trade.price))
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
                <SkeletonBlock height="350px" />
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
    const percentChange =
        priceData.length >= 2 && priceData[0].closingPrice !== 0
            ? (priceChange / priceData[0].closingPrice) * 100
            : 0;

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
                        {isPositive ? '+' : '-'}$
                        {Math.abs(priceChange).toFixed(2)} (
                        {isPositive ? '+' : ''}
                        {percentChange.toFixed(2)}%)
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
                referenceLine={firstPrice}
                isPositive={chartIsPositive}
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
