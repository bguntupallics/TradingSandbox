import { useId } from 'react';
import {
    AreaChart,
    Area,
    XAxis,
    YAxis,
    Tooltip,
    ReferenceLine,
    ResponsiveContainer,
} from 'recharts';

// Recharts passes axis values through untyped; callers know whether theirs are numbers or strings.
// eslint-disable-next-line @typescript-eslint/no-explicit-any
type AxisValue = any;

interface XAxisConfig {
    type: 'number' | 'category';
    domain?: [number, number];
    ticks?: (number | string)[];
    tickFormatter?: (value: AxisValue) => string;
    interval?: number | 'preserveStartEnd' | 'preserveStart' | 'preserveEnd';
    allowDataOverflow?: boolean;
}

interface YAxisConfig {
    domain?: [number, number] | ['auto', 'auto'];
    tickFormatter?: (value: number) => string;
    tickCount?: number;
    width?: number;
}

interface TooltipConfig {
    formatter?: (value: number) => [string, string];
    labelFormatter?: (label: AxisValue) => string;
}

interface UnifiedChartProps {
    data: { x: string | number; y: number }[];
    periods: string[];
    selectedPeriod: string;
    onPeriodChange: (period: string) => void;
    loading?: boolean;
    disabled?: boolean;
    xAxisConfig: XAxisConfig;
    yAxisConfig?: YAxisConfig;
    tooltipConfig?: TooltipConfig;
    referenceLine?: number;
    isPositive?: boolean;
    emptyMessage?: string;
}

export default function UnifiedChart({
    data,
    periods,
    selectedPeriod,
    onPeriodChange,
    loading = false,
    disabled = false,
    xAxisConfig,
    yAxisConfig,
    tooltipConfig,
    referenceLine,
    isPositive = true,
    emptyMessage = 'No data available for this period. Try a different time range.',
}: UnifiedChartProps) {
    const id = useId();
    const gradientId = `chartGradient-${id}`;
    const strokeColor = isPositive ? '#4caf50' : '#f44336';

    return (
        <div className="unified-chart">
            {loading && <div className="loading-spinner" />}

            {data.length === 0 && !loading && (
                <div className="unified-chart-empty">
                    <p className="text-secondary">{emptyMessage}</p>
                </div>
            )}

            {data.length > 0 && !loading && (
                <div className="unified-chart-plot">
                    <ResponsiveContainer width="100%" height="100%">
                        <AreaChart data={data} margin={{ top: 5, right: 40, bottom: 10, left: 5 }}>
                            <defs>
                                <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
                                    <stop offset="5%" stopColor={strokeColor} stopOpacity={0.3} />
                                    <stop offset="95%" stopColor={strokeColor} stopOpacity={0} />
                                </linearGradient>
                            </defs>
                            <XAxis
                                dataKey="x"
                                type={xAxisConfig.type}
                                domain={xAxisConfig.domain}
                                ticks={xAxisConfig.ticks}
                                tickFormatter={xAxisConfig.tickFormatter}
                                allowDataOverflow={xAxisConfig.allowDataOverflow}
                                interval={xAxisConfig.interval}
                                tick={{ fill: 'var(--text-secondary)', fontSize: 11 }}
                                axisLine={false}
                                tickLine={false}
                                tickMargin={8}
                            />
                            <YAxis
                                tick={{ fill: 'var(--text-secondary)', fontSize: 11 }}
                                axisLine={false}
                                tickLine={false}
                                tickMargin={6}
                                domain={yAxisConfig?.domain ?? ['auto', 'auto']}
                                tickCount={yAxisConfig?.tickCount ?? 6}
                                width={yAxisConfig?.width ?? 75}
                                tickFormatter={yAxisConfig?.tickFormatter}
                            />
                            <Tooltip
                                contentStyle={{
                                    backgroundColor: 'var(--bg-panel)',
                                    border: '1px solid var(--input-border)',
                                    borderRadius: '0.5rem',
                                    fontSize: '0.85rem',
                                }}
                                formatter={tooltipConfig?.formatter}
                                labelFormatter={tooltipConfig?.labelFormatter}
                            />
                            {referenceLine !== undefined && (
                                <ReferenceLine
                                    y={referenceLine}
                                    stroke="var(--control-text)"
                                    strokeWidth={1}
                                    strokeDasharray="4 4"
                                    strokeOpacity={0.5}
                                />
                            )}
                            <Area
                                type="monotone"
                                dataKey="y"
                                stroke={strokeColor}
                                strokeWidth={2}
                                fill={`url(#${gradientId})`}
                                isAnimationActive={false}
                            />
                        </AreaChart>
                    </ResponsiveContainer>
                </div>
            )}

            <div className="unified-chart-footer">
                <div className="time-period-selector">
                    {periods.map(p => (
                        <button
                            key={p}
                            className={`period-btn ${selectedPeriod === p ? 'active' : ''}`}
                            onClick={() => onPeriodChange(p)}
                            disabled={disabled || loading}
                        >
                            {p}
                        </button>
                    ))}
                </div>
            </div>
        </div>
    );
}
