import { useState, useEffect, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import { X } from 'lucide-react';
import StockSearchInput from '../components/StockSearchInput';
import { useToast } from '../contexts/ToastContext';
import { clearSearchHistory, fetchSearchHistory, removeSearchHistory } from '../services/api';
import type { SearchHistoryItem } from '../services/api';

export default function SearchPage() {
    const [symbol, setSymbol] = useState<string>('');
    const [error, setError] = useState<string | null>(null);
    const [history, setHistory] = useState<SearchHistoryItem[]>([]);
    const removalsInProgress = useRef(0);
    const navigate = useNavigate();
    const { showToast } = useToast();

    const loadHistory = () => {
        fetchSearchHistory()
            .then(setHistory)
            .catch(() => {});
    };

    useEffect(loadHistory, []);

    // Hides the searches straight away, then deletes them
    const remove = async (isRemoved: (item: SearchHistoryItem) => boolean, request: () => Promise<void>, failure: string) => {
        setHistory(prev => prev.filter(item => !isRemoved(item)));
        removalsInProgress.current++;
        try {
            await request();
        } catch {
            showToast(failure, 'error');
        }
        removalsInProgress.current--;
        // Older searches move up to fill the gap. Wait for the last removal, so that ones
        // still in progress don't reappear.
        if (removalsInProgress.current === 0) loadHistory();
    };

    const handleRemove = (sym: string) =>
        remove(item => item.symbol === sym, () => removeSearchHistory(sym), `Couldn't remove ${sym}. Please try again.`);

    const handleClear = () =>
        remove(() => true, clearSearchHistory, "Couldn't clear your recent searches. Please try again.");

    const handleSearch = (sym: string) => {
        setError(null);
        navigate(`/stock/${sym}`);
    };

    const handleError = (errorMessage: string) => {
        setError(errorMessage);
    };

    return (
        <div className="container dashboard fade-in">
            <h1>Search</h1>

            <StockSearchInput
                value={symbol}
                onChange={setSymbol}
                onSearch={handleSearch}
                onError={handleError}
                disabled={false}
                placeholder="Search stocks (e.g. NVDA, AAPL)"
            />

            {error && <p className="error">{error}</p>}

            {history.length > 0 ? (
                <div className="panel mt-1">
                    <div className="recent-search-header">
                        <h3>Recent Searches</h3>
                        <button type="button" className="recent-search-clear" onClick={handleClear}>
                            Clear all
                        </button>
                    </div>
                    <div className="holdings-list">
                        {history.map((item) => (
                            <div
                                key={item.id}
                                className="holding-row"
                                style={{ cursor: 'pointer' }}
                                onClick={() => navigate(`/stock/${item.symbol}`)}
                            >
                                <span className="holding-symbol">{item.symbol}</span>
                                <span className="recent-search-right text-secondary">
                                    {new Date(item.searchedAt).toLocaleDateString()}
                                    <button
                                        type="button"
                                        className="recent-search-remove"
                                        onClick={(e) => {
                                            e.stopPropagation();
                                            handleRemove(item.symbol);
                                        }}
                                        aria-label={`Remove ${item.symbol} from recent searches`}
                                        title="Remove"
                                    >
                                        <X size={16} />
                                    </button>
                                </span>
                            </div>
                        ))}
                    </div>
                </div>
            ) : (
                <div className="panel mt-1">
                    <p className="text-secondary empty-state">
                        Search for a stock symbol to view details, charts, and trade.
                    </p>
                </div>
            )}
        </div>
    );
}
