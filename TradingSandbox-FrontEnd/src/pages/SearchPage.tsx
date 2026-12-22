import { useState, useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import StockSearchInput from '../components/StockSearchInput';
import { fetchSearchHistory } from '../services/api';
import type { SearchHistoryItem } from '../services/api';

export default function SearchPage() {
    const [symbol, setSymbol] = useState<string>('');
    const [error, setError] = useState<string | null>(null);
    const [history, setHistory] = useState<SearchHistoryItem[]>([]);
    const navigate = useNavigate();

    useEffect(() => {
        fetchSearchHistory()
            .then(setHistory)
            .catch(() => {});
    }, []);

    const handleSearch = async (sym: string, _name?: string) => {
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
                    <h3>Recent Searches</h3>
                    <div className="holdings-list">
                        {history.map((item) => (
                            <div
                                key={item.id}
                                className="holding-row"
                                style={{ cursor: 'pointer' }}
                                onClick={() => navigate(`/stock/${item.symbol}`)}
                            >
                                <span className="holding-symbol">{item.symbol}</span>
                                <span className="text-secondary" style={{ fontSize: '0.85rem' }}>
                                    {new Date(item.searchedAt).toLocaleDateString()}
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
