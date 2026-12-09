import { useState, useRef } from 'react';
import { useNavigate } from 'react-router-dom';
import StockSearchInput from '../components/StockSearchInput';
import '../styles/global.css';

export default function SearchPage() {
    const [symbol, setSymbol] = useState<string>('');
    const [error, setError] = useState<string | null>(null);
    const navigate = useNavigate();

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

            <div className="panel mt-1">
                <p className="text-secondary empty-state">
                    Search for a stock symbol to view details, charts, and trade.
                </p>
            </div>
        </div>
    );
}
