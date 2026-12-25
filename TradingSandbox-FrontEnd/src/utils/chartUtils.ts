// Convert a timestamp to minutes since midnight in ET
export const toETMinutes = (dateStr: string): number => {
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

// The Eastern Time calendar date of a timestamp, as YYYY-MM-DD
export const toETDate = (dateStr: string): string =>
    new Date(dateStr).toLocaleDateString('en-CA', { timeZone: 'America/New_York' });

// Format minutes since midnight as a time label
export const formatMarketTime = (minutes: number): string => {
    const h = Math.floor(minutes / 60);
    const m = minutes % 60;
    const period = h >= 12 ? 'PM' : 'AM';
    const h12 = h > 12 ? h - 12 : h === 0 ? 12 : h;
    if (m === 0) return `${h12} ${period}`;
    return `${h12}:${m.toString().padStart(2, '0')} ${period}`;
};

export const MARKET_OPEN = 9 * 60 + 30;  // 570
export const MARKET_CLOSE = 16 * 60;      // 960

// Pick ~targetCount evenly-spaced tick values from a category data array,
// always including the last item (today). Returns the x values to use as ticks.
export function pickCategoryTicks(
    data: { x: string | number }[],
    targetCount = 6,
): (string | number)[] {
    if (data.length <= targetCount) {
        return data.map(d => d.x);
    }
    const last = data.length - 1;
    // Space the first (targetCount - 1) ticks evenly, then append the last
    const step = last / (targetCount - 1);
    const ticks: (string | number)[] = [];
    for (let i = 0; i < targetCount - 1; i++) {
        ticks.push(data[Math.round(i * step)].x);
    }
    // Always include the last data point
    const lastTick = data[last].x;
    if (ticks[ticks.length - 1] !== lastTick) {
        ticks.push(lastTick);
    }
    return ticks;
}

// Axis ticks every `step` minutes from `first` to the close
export function sessionTicks(close: number, step: number, first: number = MARKET_OPEN): number[] {
    const ticks: number[] = [];
    for (let t = first; t <= close; t += step) ticks.push(t);
    return ticks;
}
