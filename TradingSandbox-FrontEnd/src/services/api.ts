// src/services/api.ts

export const API_BASE = import.meta.env.VITE_API_BASE || '';

export async function fetchApi<T = never>(
    path: string,
    options: RequestInit = {}
): Promise<T> {
    const headers = new Headers(options.headers);
    if (options.body) {
        headers.set('Content-Type', 'application/json');
    }

    const res = await fetch(`${API_BASE}${path}`, {
        ...options,
        headers,
        credentials: 'include',
    });

    if (res.status === 401) {
        window.dispatchEvent(new Event('auth:unauthorized'));
        throw new Error('Unauthorized');
    }

    if (!res.ok) {
        const text = await res.text();
        let message = text || res.statusText;
        try {
            const json = JSON.parse(text);
            message = json.error || json.message || message;
        } catch {
            // Body isn't JSON (e.g. a proxy error page) — use it as-is
        }
        throw new Error(message);
    }

    if (res.status === 204 || res.headers.get('content-length') === '0') {
        return undefined as T;
    }

    return (await res.json()) as T;
}

export function getErrorMessage(err: unknown): string {
    if (err instanceof Error) return err.message;
    if (typeof err === 'string') return err;
    return 'An unexpected error occurred';
}

// --- Paginated Response ---
export interface PaginatedResponse<T> {
    content: T[];
    totalElements: number;
    totalPages: number;
    size: number;
    number: number;
    first: boolean;
    last: boolean;
}

// Time period types and API function
export type TimePeriod = '1D' | '1W' | '1M' | '3M' | '6M' | '1Y' | '5Y' | 'ALL';

export interface PriceData {
    symbol: string;
    timestamp: string;
    dateLabel: string;
    closingPrice: number;
}

export interface StockSuggestion {
    symbol: string;
    name: string;
    exchange: string;
}

export interface StockSearchResult {
    suggestions: StockSuggestion[];
}

export interface StockValidation {
    valid: boolean;
    symbol?: string;
    name?: string;
    exchange?: string;
    tradable?: boolean;
    error?: string;
}

export async function fetchPricesByPeriod(
    symbol: string,
    period: TimePeriod
): Promise<PriceData[]> {
    return fetchApi<PriceData[]>(`/api/prices/${symbol}/period/${period}`);
}

export interface MarketHours {
    open: string;
    close: string; // earlier than 4 PM on half days
}

/** What a stock's change on a given day is measured against. */
export interface StockDay {
    previousClose: number | null;
    close: number | null; // official close, once published
    hours: MarketHours | null; // null if the market didn't open
}

export async function fetchStockDay(symbol: string, date: string): Promise<StockDay> {
    return fetchApi<StockDay>(`/api/prices/${symbol}/day/${date}`);
}

/** Regular hours on a date (YYYY-MM-DD), or null if the market doesn't open. */
export async function fetchMarketHours(date: string): Promise<MarketHours | null> {
    return fetchApi<MarketHours | null>(`/api/prices/market-hours/${date}`);
}

export async function searchStocks(
    query: string,
    limit: number = 10
): Promise<StockSuggestion[]> {
    if (!query || query.trim().length < 1) {
        return [];
    }
    const result = await fetchApi<StockSearchResult>(
        `/api/prices/search/${encodeURIComponent(query.trim())}?limit=${limit}`
    );
    return result.suggestions || [];
}

export async function validateStock(symbol: string): Promise<StockValidation> {
    try {
        return await fetchApi<StockValidation>(
            `/api/prices/validate/${encodeURIComponent(symbol.trim().toUpperCase())}`
        );
    } catch (err) {
        const message = (err as Error).message;
        return {
            valid: false,
            error: message || `Stock symbol '${symbol}' not found`,
        };
    }
}

// --- Trading Types ---

/** An order for a number of shares or a dollar amount. */
export type TradeRequest = {
    symbol: string;
    type: 'BUY' | 'SELL';
} & ({ quantity: number } | { amount: number });

export interface TradeResult {
    tradeId: number;
    symbol: string;
    type: string;
    quantity: number;
    amount: number | null; // what was asked for, if ordered in dollars
    pricePerShare: number;
    totalCost: number;
    remainingCashBalance: number;
    executedAt: string;
    queued: boolean;
}

export interface HoldingData {
    symbol: string;
    quantity: number;
    averageCost: number;
    currentPrice: number;
    marketValue: number;
    totalGainLoss: number;
    totalGainLossPercent: number;
}

export interface PortfolioData {
    cashBalance: number;
    reservedCash: number; // set aside for queued buys
    holdingsValue: number;
    totalPortfolioValue: number;
    totalGainLoss: number;
    holdings: HoldingData[];
}

/** The portfolio at the last close, available while the market is closed. */
export interface PortfolioClose {
    value: number;
    preMarket: boolean; // today's session hasn't started yet
    unchangedPrices: Record<string, number> | null; // closes of holdings that haven't traded since
}

export interface TradeHistoryItem {
    id: number;
    symbol: string;
    type: string;
    quantity: number;
    pricePerShare: number;
    totalCost: number;
    executedAt: string;
}

export interface MarketStatus {
    open: boolean;
    nextOpen: string;
    nextClose: string;
}

// --- Pending Orders ---

export interface PendingOrder {
    id: number;
    symbol: string;
    type: string;
    quantity: number;
    amount: number | null; // set if ordered in dollars; quantity is then 0
    status: string;
    reservedAmount: number;
    createdAt: string;
    executedAt: string | null;
    executedPrice: number | null;
    cancelReason: string | null;
}

// --- Watchlist ---

export interface WatchlistItem {
    id: number;
    symbol: string;
    addedAt: string;
    currentPrice: number | null;
}

// --- Notifications ---

export interface NotificationItem {
    id: number;
    type: string;
    title: string;
    message: string;
    read: boolean;
    createdAt: string;
    referenceId: number | null;
    referenceType: string | null;
}

// --- Portfolio History ---

export interface PortfolioSnapshot {
    date: string;
    totalValue: number;
    cashBalance: number;
    holdingsValue: number;
}

// --- Company Info ---

export interface CompanyInfo {
    symbol: string;
    name: string | null;
    sector: string | null;
    industry: string | null;
    description: string | null;
    marketCap: number | null;
    peRatio: number | null;
    eps: number | null;
    dividendYield: number | null;
    high52w: number | null;
    low52w: number | null;
    avgVolume: number | null;
    beta: number | null;
}

// --- Trading API Functions ---

export async function executeTrade(request: TradeRequest): Promise<TradeResult> {
    return fetchApi<TradeResult>('/api/trade/execute', {
        method: 'POST',
        body: JSON.stringify(request),
    });
}

export async function fetchPortfolio(): Promise<PortfolioData> {
    return fetchApi<PortfolioData>('/api/trade/portfolio');
}

export async function fetchPortfolioClose(): Promise<PortfolioClose | null> {
    return fetchApi<PortfolioClose | null>('/api/trade/portfolio/close');
}

/** How many shares of a stock the user owns. */
export async function fetchSharesOwned(symbol: string): Promise<number> {
    const { quantity } = await fetchApi<{ quantity: number }>(`/api/trade/holdings/${symbol}`);
    return quantity;
}

export async function fetchTradeHistory(): Promise<TradeHistoryItem[]> {
    return fetchApi<TradeHistoryItem[]>('/api/trade/history');
}

export async function fetchMarketStatus(): Promise<MarketStatus> {
    return fetchApi<MarketStatus>('/api/prices/market-status');
}

// --- Pending Orders API ---

export async function fetchPendingOrders(): Promise<PendingOrder[]> {
    return fetchApi<PendingOrder[]>('/api/trade/pending-orders');
}

export async function cancelPendingOrder(orderId: number): Promise<void> {
    await fetchApi('/api/trade/pending-orders/' + orderId, { method: 'DELETE' });
}

// --- Watchlist API ---

export async function fetchWatchlist(): Promise<WatchlistItem[]> {
    return fetchApi<WatchlistItem[]>('/api/watchlist');
}

export async function addToWatchlist(symbol: string): Promise<WatchlistItem> {
    return fetchApi<WatchlistItem>(`/api/watchlist/${encodeURIComponent(symbol)}`, { method: 'POST' });
}

export async function removeFromWatchlist(symbol: string): Promise<void> {
    await fetchApi(`/api/watchlist/${encodeURIComponent(symbol)}`, { method: 'DELETE' });
}

export async function checkWatchlistStatus(symbol: string): Promise<boolean> {
    const result = await fetchApi<{ watching: boolean }>(`/api/watchlist/${encodeURIComponent(symbol)}/status`);
    return result.watching;
}

// --- Notifications API ---

export async function fetchNotifications(page: number = 0, size: number = 20): Promise<PaginatedResponse<NotificationItem>> {
    return fetchApi<PaginatedResponse<NotificationItem>>(`/api/notifications?page=${page}&size=${size}`);
}

export async function fetchUnreadCount(): Promise<number> {
    const result = await fetchApi<{ count: number }>('/api/notifications/unread-count');
    return result.count;
}

export async function markNotificationRead(id: number): Promise<void> {
    await fetchApi(`/api/notifications/${id}/read`, { method: 'POST' });
}

export async function markAllNotificationsRead(): Promise<void> {
    await fetchApi('/api/notifications/mark-all-read', { method: 'POST' });
}

// --- Portfolio History API ---

export async function fetchPortfolioHistory(days: number = 30): Promise<PortfolioSnapshot[]> {
    return fetchApi<PortfolioSnapshot[]>(`/api/trade/portfolio/history?days=${days}`);
}

// --- Company Info API ---

export async function fetchCompanyInfo(symbol: string): Promise<CompanyInfo> {
    return fetchApi<CompanyInfo>(`/api/prices/company-info/${encodeURIComponent(symbol)}`);
}

// --- Search History ---

export interface SearchHistoryItem {
    id: number;
    symbol: string;
    searchedAt: string;
}

export async function fetchSearchHistory(): Promise<SearchHistoryItem[]> {
    return fetchApi<SearchHistoryItem[]>('/api/search-history');
}

export async function removeSearchHistory(symbol: string): Promise<void> {
    await fetchApi(`/api/search-history/${encodeURIComponent(symbol)}`, { method: 'DELETE' });
}

export async function clearSearchHistory(): Promise<void> {
    await fetchApi('/api/search-history', { method: 'DELETE' });
}

export async function recordSearchHistory(symbol: string): Promise<void> {
    await fetchApi(`/api/search-history/${encodeURIComponent(symbol)}`, { method: 'POST' });
}

// --- Account API ---

export async function resetAccount(): Promise<void> {
    await fetchApi('/api/account/reset', { method: 'POST' });
}
