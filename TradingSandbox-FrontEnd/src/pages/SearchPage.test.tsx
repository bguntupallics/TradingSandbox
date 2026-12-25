import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Routes, Route, useParams } from 'react-router-dom';
import SearchPage from './SearchPage';

vi.mock('../services/api', async (importOriginal) => ({
    ...(await importOriginal<typeof import('../services/api')>()),
    searchStocks: vi.fn(),
    validateStock: vi.fn(),
    fetchSearchHistory: vi.fn(),
    removeSearchHistory: vi.fn(),
    clearSearchHistory: vi.fn(),
}));

const mockShowToast = vi.fn();
vi.mock('../contexts/ToastContext', () => ({ useToast: () => ({ showToast: mockShowToast }) }));

import { searchStocks, validateStock, fetchSearchHistory, removeSearchHistory, clearSearchHistory } from '../services/api';

const mockSearchStocks = vi.mocked(searchStocks);
const mockValidateStock = vi.mocked(validateStock);
const mockFetchSearchHistory = vi.mocked(fetchSearchHistory);
const mockRemoveSearchHistory = vi.mocked(removeSearchHistory);
const mockClearSearchHistory = vi.mocked(clearSearchHistory);

const searched = (...symbols: string[]) =>
    symbols.map((symbol, id) => ({ id, symbol, searchedAt: '2025-07-10T14:00:00Z' }));

function StockPageStub() {
    return <div>Stock page: {useParams().symbol}</div>;
}

const renderSearch = () =>
    render(
        <MemoryRouter initialEntries={['/search']}>
            <Routes>
                <Route path="/search" element={<SearchPage />} />
                <Route path="/stock/:symbol" element={<StockPageStub />} />
            </Routes>
        </MemoryRouter>
    );

describe('SearchPage', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        mockValidateStock.mockResolvedValue({ valid: true, symbol: 'AAPL', name: 'Apple Inc.' });
        mockSearchStocks.mockResolvedValue([]);
        mockFetchSearchHistory.mockResolvedValue([]);
    });

    it('renders heading, input and button', () => {
        renderSearch();
        expect(screen.getByRole('heading', { name: /search/i })).toBeInTheDocument();
        expect(screen.getByPlaceholderText(/nvda/i)).toBeInTheDocument();
        expect(screen.getByRole('button', { name: /search/i })).toBeInTheDocument();
    });

    it('shows error when searching with empty symbol', async () => {
        renderSearch();
        await userEvent.click(screen.getByRole('button', { name: /search/i }));
        expect(screen.getByText(/please enter a ticker symbol/i)).toBeInTheDocument();
    });

    it('converts input to uppercase', async () => {
        renderSearch();
        const input = screen.getByPlaceholderText(/nvda/i);
        await userEvent.type(input, 'aapl');
        expect(input).toHaveValue('AAPL');
    });

    it('navigates to the stock page on search', async () => {
        renderSearch();
        await userEvent.type(screen.getByPlaceholderText(/nvda/i), 'AAPL');
        await userEvent.click(screen.getByRole('button', { name: /search/i }));
        expect(await screen.findByText('Stock page: AAPL')).toBeInTheDocument();
    });

    it('navigates on Enter key press', async () => {
        renderSearch();
        await userEvent.type(screen.getByPlaceholderText(/nvda/i), 'AAPL{Enter}');
        expect(await screen.findByText('Stock page: AAPL')).toBeInTheDocument();
    });

    it('shows the validation error and stays put for an unknown symbol', async () => {
        mockValidateStock.mockResolvedValue({ valid: false, error: 'Symbol XXXX not found' });
        renderSearch();
        await userEvent.type(screen.getByPlaceholderText(/nvda/i), 'XXXX{Enter}');
        expect(await screen.findByText(/symbol XXXX not found/i)).toBeInTheDocument();
        expect(screen.queryByText(/stock page/i)).not.toBeInTheDocument();
    });

    it('shows a validating state while the symbol is checked', async () => {
        mockValidateStock.mockReturnValue(new Promise(() => {}));
        renderSearch();
        await userEvent.type(screen.getByPlaceholderText(/nvda/i), 'AAPL');
        await userEvent.click(screen.getByRole('button', { name: /search/i }));
        await waitFor(() => expect(screen.getByText(/validating/i)).toBeInTheDocument());
    });

    it('lists recent searches and links to them', async () => {
        mockFetchSearchHistory.mockResolvedValue([
            { id: 1, symbol: 'MSFT', searchedAt: '2025-07-10T14:00:00Z' },
        ]);
        renderSearch();
        await userEvent.click(await screen.findByText('MSFT'));
        expect(await screen.findByText('Stock page: MSFT')).toBeInTheDocument();
    });

    it('removes a recent search without opening it, and older ones move up', async () => {
        mockFetchSearchHistory.mockResolvedValueOnce(searched('MSFT', 'NVDA')).mockResolvedValue(searched('NVDA', 'TSLA'));
        mockRemoveSearchHistory.mockResolvedValue(undefined);
        renderSearch();
        await userEvent.click(await screen.findByRole('button', { name: 'Remove MSFT from recent searches' }));

        expect(mockRemoveSearchHistory).toHaveBeenCalledWith('MSFT');
        expect(await screen.findByText('TSLA')).toBeInTheDocument();
        expect(screen.queryByText('MSFT')).not.toBeInTheDocument();
        expect(screen.queryByText(/stock page/i)).not.toBeInTheDocument();
    });

    it('puts a search back if removing it fails', async () => {
        mockFetchSearchHistory.mockResolvedValue(searched('MSFT'));
        mockRemoveSearchHistory.mockRejectedValue(new Error('offline'));
        renderSearch();
        await userEvent.click(await screen.findByRole('button', { name: /remove MSFT/i }));

        await waitFor(() => expect(mockShowToast).toHaveBeenCalledWith(expect.stringContaining('MSFT'), 'error'));
        expect(await screen.findByText('MSFT')).toBeInTheDocument();
    });

    it('clears all recent searches', async () => {
        mockFetchSearchHistory.mockResolvedValueOnce(searched('MSFT', 'NVDA')).mockResolvedValue([]);
        mockClearSearchHistory.mockResolvedValue(undefined);
        renderSearch();
        await userEvent.click(await screen.findByRole('button', { name: 'Clear all' }));

        expect(mockClearSearchHistory).toHaveBeenCalledOnce();
        expect(await screen.findByText(/search for a stock symbol/i)).toBeInTheDocument();
        expect(screen.queryByText('MSFT')).not.toBeInTheDocument();
        expect(screen.queryByRole('button', { name: 'Clear all' })).not.toBeInTheDocument();
    });

    it('brings searches back if clearing them fails', async () => {
        mockFetchSearchHistory.mockResolvedValue(searched('MSFT', 'NVDA'));
        mockClearSearchHistory.mockRejectedValue(new Error('offline'));
        renderSearch();
        await userEvent.click(await screen.findByRole('button', { name: 'Clear all' }));

        await waitFor(() => expect(mockShowToast).toHaveBeenCalledWith(expect.stringMatching(/couldn't clear/i), 'error'));
        expect(await screen.findByText('NVDA')).toBeInTheDocument();
    });
});
