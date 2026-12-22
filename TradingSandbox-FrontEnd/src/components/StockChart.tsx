import { useMemo } from 'react';
import type { PriceData, TimePeriod } from '../services/api';
import TimePeriodSelector from './TimePeriodSelector';
import {
    LineChart,
    Line,
    XAxis,
    YAxis,
    CartesianGrid,
    Tooltip,
    ResponsiveContainer,
    ReferenceLine,
} from 'recharts';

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

const formatMarketTime = (minutes: number): string => {
    const h = Math.floor(minutes / 60);
    const m = minutes % 60;
    const period = h >= 12 ? 'PM' : 'AM';
    const h12 = h > 12 ? h - 12 : h === 0 ? 12 : h;
    if (m === 0) return `${h12} ${period}`;
    return `${h12}:${m.toString().padStart(2, '0')} ${period}`;
};

const MARKET_OPEN = 9 * 60 + 30;
const MARKET_CLOSE = 16 * 60;
const MARKET_TICKS = [600, 720, 840, 960];

const PERIOD_LABELS: Record<TimePeriod, string> = {
    '1D': 'Today',
    '1W': 'Past Week',
    '1M': 'Past Month',
    '3M': 'Past 3 Months',
    '6M': 'Past 6 Months',
    '1Y': 'Past Year',
    '5Y': 'Past 5 Years',
};

interface StockChartProps {
    priceData: PriceData[];
    selectedPeriod: TimePeriod;
    onPeriodChange: (period: TimePeriod) => void;
    loading: boolean;
    disabled?: boolean;
}

export default function StockChart({
    priceData,
    selectedPeriod,
    onPeriodChange,
    loading,
    disabled,
}: StockChartProps) {
    const isIntraday = selectedPeriod === '1D';

    // For 1D, add a numeric minute field for the fixed market-hours axis
    const chartData = useMemo(() => {
        if (!isIntraday) return priceData;
        return priceData.map(d => ({
            ...d,
            minute: toETMinutes(d.timestamp),
        }));
    }, [priceData, isIntraday]);

    // Compute Y-axis domain with padding
    const prices = priceData.map((d) => d.closingPrice);
    const minPrice = prices.length > 0 ? Math.min(...prices) : 0;
    const maxPrice = prices.length > 0 ? Math.max(...prices) : 0;
    const pricePadding = (maxPrice - minPrice) * 0.05 || 1;
    const yDomain: [number, number] = [
        Math.floor((minPrice - pricePadding) * 100) / 100,
        Math.ceil((maxPrice + pricePadding) * 100) / 100,
    ];

    // Choose how many X-axis labels to show (category mode only)
    const xTickInterval =
        priceData.length <= 7 ? 0 : Math.ceil(priceData.length / 6) - 1;

    // Compute dollar and percent return
    const firstPrice = priceData.length ? priceData[0].closingPrice : 0;
    const lastPrice = priceData.length
        ? priceData[priceData.length - 1].closingPrice
        : 0;
    const dollarReturn = lastPrice - firstPrice;
    const percentReturn =
        firstPrice !== 0 ? (dollarReturn / firstPrice) * 100 : 0;
    const isPositive = dollarReturn >= 0;

    return (
        <div>
            {/* Return values */}
            {priceData.length > 0 && (
                <div className="price-panel return-panel">
                    <div className="return-values">
                        <h2
                            className={
                                isPositive
                                    ? 'return-value positive'
                                    : 'return-value negative'
                            }
                        >
                            {isPositive ? '+' : '-'}$
                            {Math.abs(dollarReturn).toFixed(2)} (
                            {Math.abs(percentReturn).toFixed(2)}%)
                        </h2>
                    </div>
                </div>
            )}

            {/* Time period selector */}
            <TimePeriodSelector
                selectedPeriod={selectedPeriod}
                onPeriodChange={onPeriodChange}
                disabled={disabled || loading}
            />

            {/* Loading state */}
            {loading && <div className="loading-spinner" />}

            {/* Empty state */}
            {priceData.length === 0 && !loading && (
                <div className="price-panel chart-panel">
                    <h2>{PERIOD_LABELS[selectedPeriod]}</h2>
                    <p
                        className="text-secondary"
                        style={{ textAlign: 'center', padding: '3rem 0' }}
                    >
                        No data available for this period. Try a different time
                        range.
                    </p>
                </div>
            )}

            {/* Chart */}
            {priceData.length > 0 && !loading && (
                <div className="price-panel chart-panel">
                    <h2>{PERIOD_LABELS[selectedPeriod]}</h2>
                    <ResponsiveContainer width="100%" height={350}>
                        <LineChart
                            data={chartData}
                            margin={{
                                top: 10,
                                right: 20,
                                bottom: 20,
                                left: 5,
                            }}
                        >
                            <CartesianGrid
                                strokeDasharray="3 3"
                                stroke="var(--input-border)"
                                strokeOpacity={0.4}
                                vertical={false}
                            />
                            <ReferenceLine
                                y={firstPrice}
                                stroke="var(--control-text)"
                                strokeWidth={1}
                                strokeDasharray="4 4"
                                strokeOpacity={0.5}
                            />
                            <XAxis
                                dataKey={isIntraday ? 'minute' : 'dateLabel'}
                                type={isIntraday ? 'number' : 'category'}
                                domain={isIntraday ? [MARKET_OPEN, MARKET_CLOSE] : undefined}
                                ticks={isIntraday ? MARKET_TICKS : undefined}
                                tickFormatter={isIntraday ? formatMarketTime : undefined}
                                allowDataOverflow={isIntraday}
                                interval={isIntraday ? 0 : xTickInterval}
                                tick={{
                                    fill: 'var(--text-secondary)',
                                    fontSize: 12,
                                }}
                                axisLine={{ stroke: 'var(--input-border)' }}
                                tickLine={false}
                                tickMargin={8}
                            />
                            <YAxis
                                tick={{
                                    fill: 'var(--text-secondary)',
                                    fontSize: 12,
                                }}
                                domain={yDomain}
                                tickCount={6}
                                width={70}
                                axisLine={false}
                                tickLine={false}
                                tickMargin={6}
                                tickFormatter={(price: number) =>
                                    `$${price.toFixed(2)}`
                                }
                            />
                            <Tooltip
                                contentStyle={{
                                    backgroundColor: 'var(--bg-panel)',
                                    border: '1px solid var(--input-border)',
                                    borderRadius: '0.5rem',
                                    fontSize: '0.875rem',
                                }}
                                labelFormatter={isIntraday
                                    ? (label: number) => `${formatMarketTime(label)} ET`
                                    : (label) => `${label}`}
                                formatter={(value: number) => [
                                    `$${value.toFixed(2)}`,
                                    'Price',
                                ]}
                            />
                            <Line
                                type="linear"
                                dataKey="closingPrice"
                                stroke={isPositive ? '#4caf50' : '#f44336'}
                                strokeWidth={2}
                                dot={false}
                                isAnimationActive={true}
                                animationDuration={isIntraday ? 800 : 300}
                                animationEasing="ease-in-out"
                            />
                        </LineChart>
                    </ResponsiveContainer>
                </div>
            )}
        </div>
    );
}
