import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import TradePanel from './TradePanel';

vi.mock('../services/api', async (importOriginal) => ({
    ...(await importOriginal<typeof import('../services/api')>()),
    executeTrade: vi.fn(),
    fetchMarketStatus: vi.fn(),
    fetchSharesOwned: vi.fn(),
    fetchApi: vi.fn(),
}));
vi.mock('../contexts/ToastContext', () => ({ useToast: () => ({ showToast: vi.fn() }) }));

import { executeTrade, fetchApi, fetchMarketStatus, fetchSharesOwned } from '../services/api';

const mockExecute = vi.mocked(executeTrade);

const filled = {
    tradeId: 1, symbol: 'AAPL', type: 'BUY', quantity: 0.25, amount: 50, pricePerShare: 200,
    totalCost: 50, remainingCashBalance: 950, executedAt: '2026-12-28T15:00:00Z', queued: false,
};

async function renderPanel(sharesOwned = 1.5) {
    vi.mocked(fetchSharesOwned).mockResolvedValue(sharesOwned);
    render(<TradePanel symbol="AAPL" latestPrice={200} onTradeComplete={() => {}} />);
    await screen.findByText('$1,000.00');
}

const click = (name: string | RegExp) => userEvent.click(screen.getByRole('button', { name }));
const type = (text: string) => userEvent.type(screen.getByRole('textbox'), text);

describe('TradePanel', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        vi.mocked(fetchApi).mockResolvedValue(1000);
        vi.mocked(fetchMarketStatus).mockResolvedValue({ open: true, nextOpen: '', nextClose: '' });
        mockExecute.mockResolvedValue(filled);
    });

    it('buys in dollars', async () => {
        await renderPanel();
        await click('Dollars');
        await type('50');
        expect(screen.getByText('Estimated Shares').nextSibling).toHaveTextContent('0.25');

        await click('Review Buy Order');
        await click('Confirm Buy');
        expect(mockExecute).toHaveBeenCalledWith({ symbol: 'AAPL', type: 'BUY', amount: 50 });
        expect(await screen.findByText(/bought 0.25 shares of AAPL at \$200.00/i)).toBeInTheDocument();
    });

    it('buys in shares, including small fractions', async () => {
        await renderPanel();
        await type('0.292795');
        await click('Review Buy Order');
        await click('Confirm Buy');
        expect(mockExecute).toHaveBeenCalledWith({ symbol: 'AAPL', type: 'BUY', quantity: 0.292795 });
    });

    it('clears the number when switching units', async () => {
        await renderPanel();
        await type('4');
        await click('Dollars');
        expect(screen.getByRole('textbox')).toHaveValue('');
    });

    it('limits decimals to cents for dollars and six places for shares', async () => {
        await renderPanel();
        await type('1.1234567');
        expect(screen.getByRole('textbox')).toHaveValue('1.123456');
        await click('Dollars');
        await type('1.999');
        expect(screen.getByRole('textbox')).toHaveValue('1.99');
    });

    it.each([
        ['0.50', /at least \$1\.00/i],
        ['1000.01', /insufficient funds/i],
    ])('blocks buying $%s', async (amount, message) => {
        await renderPanel();
        await click('Dollars');
        await type(amount);
        expect(screen.getByText(message)).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Review Buy Order' })).toBeDisabled();
    });

    it('allows selling up to the value shown, but no more', async () => {
        await renderPanel();
        await click('Sell');
        await click('Dollars');
        await type('300');
        expect(screen.getByRole('button', { name: 'Review Sell Order' })).toBeEnabled();
        await userEvent.clear(screen.getByRole('textbox'));
        await type('300.01');
        expect(screen.getByText('You only have 1.5 shares ($300.00)')).toBeInTheDocument();
        expect(screen.getByRole('button', { name: 'Review Sell Order' })).toBeDisabled();
    });

    it('sells everything as an exact number of shares', async () => {
        await renderPanel(0.292795);
        await click('Sell');
        await click('Dollars');
        await click('Sell all');
        await click('Review Sell Order');
        await click('Confirm Sell');
        expect(mockExecute).toHaveBeenCalledWith({ symbol: 'AAPL', type: 'SELL', quantity: 0.292795 });
    });

    it('explains that a queued dollar order fills at the opening price', async () => {
        vi.mocked(fetchMarketStatus).mockResolvedValue({ open: false, nextOpen: '', nextClose: '' });
        mockExecute.mockResolvedValue({ ...filled, quantity: 0, queued: true });
        await renderPanel();
        await click('Dollars');
        await type('50');
        await click('Review Buy Order');
        expect(screen.getByText(/shares will depend on the price then/i)).toBeInTheDocument();
        await click('Confirm Buy');
        expect(await screen.findByText(/buy \$50.00 of AAPL will execute/i)).toBeInTheDocument();
    });
});
