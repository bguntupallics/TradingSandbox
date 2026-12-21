import { API_BASE } from './api';

type PriceCallback = (symbol: string, price: number, timestamp: string) => void;

interface Subscription {
    symbols: Set<string>;
    callback: PriceCallback;
}

class PriceWebSocket {
    private ws: WebSocket | null = null;
    private subscriptions = new Map<number, Subscription>();
    private nextId = 0;
    private reconnectDelay = 1000;
    private maxReconnectDelay = 30000;
    private reconnectTimer: ReturnType<typeof setTimeout> | null = null;
    private closing = false;

    private getUrl(): string {
        // Derive WS URL from API_BASE (same-origin, cookie auth works automatically)
        if (API_BASE) {
            const url = new URL(API_BASE);
            const protocol = url.protocol === 'https:' ? 'wss:' : 'ws:';
            return `${protocol}//${url.host}/ws/prices`;
        }
        // Same origin
        const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
        return `${protocol}//${window.location.host}/ws/prices`;
    }

    private connect(): void {
        if (this.ws?.readyState === WebSocket.OPEN || this.ws?.readyState === WebSocket.CONNECTING) {
            return;
        }

        this.closing = false;
        this.ws = new WebSocket(this.getUrl());

        this.ws.onopen = () => {
            this.reconnectDelay = 1000;
            // Re-subscribe all active symbols
            const allSymbols = this.getAllSymbols();
            if (allSymbols.length > 0) {
                this.sendMessage({ type: 'subscribe', symbols: allSymbols });
            }
        };

        this.ws.onmessage = (event) => {
            try {
                const data = JSON.parse(event.data);
                if (data.type === 'price_update') {
                    this.subscriptions.forEach((sub) => {
                        if (sub.symbols.has(data.symbol)) {
                            sub.callback(data.symbol, data.price, data.timestamp);
                        }
                    });
                }
            } catch {
                // Ignore malformed messages
            }
        };

        this.ws.onclose = () => {
            this.ws = null;
            if (!this.closing && this.subscriptions.size > 0) {
                this.scheduleReconnect();
            }
        };

        this.ws.onerror = () => {
            // onclose will fire after this
        };
    }

    private scheduleReconnect(): void {
        if (this.reconnectTimer) return;
        this.reconnectTimer = setTimeout(() => {
            this.reconnectTimer = null;
            if (this.subscriptions.size > 0 && !this.closing) {
                this.connect();
            }
        }, this.reconnectDelay);
        this.reconnectDelay = Math.min(this.reconnectDelay * 2, this.maxReconnectDelay);
    }

    private sendMessage(msg: { type: string; symbols: string[] }): void {
        if (this.ws?.readyState === WebSocket.OPEN) {
            this.ws.send(JSON.stringify(msg));
        }
    }

    private getAllSymbols(): string[] {
        const all = new Set<string>();
        this.subscriptions.forEach((sub) => {
            sub.symbols.forEach((s) => all.add(s));
        });
        return Array.from(all);
    }

    /**
     * Subscribe to price updates for the given symbols.
     * Returns an unsubscribe function.
     */
    subscribe(symbols: string[], callback: PriceCallback): () => void {
        const id = this.nextId++;
        const symbolSet = new Set(symbols.map((s) => s.toUpperCase()));
        this.subscriptions.set(id, { symbols: symbolSet, callback });

        // Connect if this is the first subscription
        if (this.subscriptions.size === 1) {
            this.connect();
        } else {
            // Send subscribe for new symbols
            this.sendMessage({ type: 'subscribe', symbols: Array.from(symbolSet) });
        }

        return () => {
            this.subscriptions.delete(id);

            // Figure out which symbols are no longer needed
            const stillNeeded = this.getAllSymbols();
            const toUnsub = Array.from(symbolSet).filter((s) => !stillNeeded.includes(s));
            if (toUnsub.length > 0) {
                this.sendMessage({ type: 'unsubscribe', symbols: toUnsub });
            }

            // Close connection when last subscriber leaves
            if (this.subscriptions.size === 0) {
                this.close();
            }
        };
    }

    private close(): void {
        this.closing = true;
        if (this.reconnectTimer) {
            clearTimeout(this.reconnectTimer);
            this.reconnectTimer = null;
        }
        if (this.ws) {
            this.ws.close();
            this.ws = null;
        }
        this.reconnectDelay = 1000;
    }
}

// Singleton instance — one WebSocket per browser tab
export const priceWebSocket = new PriceWebSocket();
