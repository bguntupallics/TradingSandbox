import { useNavigate } from 'react-router-dom';
import { HelpCircle } from 'lucide-react';

export default function HelpPage() {
    const navigate = useNavigate();

    const link = (label: string, to: string) => (
        <span
            style={{ color: 'var(--accent-green)', cursor: 'pointer', fontWeight: 500 }}
            onClick={() => navigate(to)}
        >
            {label}
        </span>
    );

    return (
        <div className="container dashboard fade-in">
            <div style={{ display: 'flex', alignItems: 'center', gap: '0.5rem', marginBottom: '1rem' }}>
                <HelpCircle size={24} />
                <h1 style={{ marginBottom: 0 }}>How to Use TradingSandbox</h1>
            </div>

            <div className="panel">
                <h3>Getting Started</h3>
                <p className="text-secondary" style={{ fontSize: '0.875rem', lineHeight: 1.6, marginTop: '0.5rem' }}>
                    TradingSandbox is a paper trading platform. You start with $100,000 in virtual cash
                    and can buy and sell real stocks using live market data — no real money is involved.
                    Your portfolio tracks gains and losses just like a real brokerage account.
                </p>
            </div>

            <div className="panel mt-1">
                <h3>Searching for Stocks</h3>
                <p className="text-secondary" style={{ fontSize: '0.875rem', lineHeight: 1.6, marginTop: '0.5rem' }}>
                    Use the {link('Search', '/search')} page to find stocks by ticker symbol or company name.
                    Type a symbol like "AAPL" or a name like "Apple" and select a result to view its
                    detail page with live pricing, charts, and company info.
                </p>
            </div>

            <div className="panel mt-1">
                <h3>Trading</h3>
                <p className="text-secondary" style={{ fontSize: '0.875rem', lineHeight: 1.6, marginTop: '0.5rem' }}>
                    On any stock's detail page, use the trade panel to buy or sell. Order in{' '}
                    <strong>shares</strong>, including fractions, or in <strong>dollars</strong>: buying
                    $50 of a stock gets you however many shares $50 pays for (minimum $1).
                    Orders fill immediately at the current price during market hours. When the market
                    is closed they wait for the next open and fill at the price then, so the number of
                    shares in a dollar order is only known at that point. You can cancel waiting orders
                    from your dashboard, and you can only sell shares you currently hold.
                </p>
            </div>

            <div className="panel mt-1">
                <h3>Portfolio & Dashboard</h3>
                <p className="text-secondary" style={{ fontSize: '0.875rem', lineHeight: 1.6, marginTop: '0.5rem' }}>
                    Your {link('Dashboard', '/dashboard')} shows your total portfolio value, a performance
                    chart over various time periods, your current holdings, watchlist, and recent trades.
                    The chart updates in real time during market hours.
                </p>
            </div>

            <div className="panel mt-1">
                <h3>Watchlist</h3>
                <p className="text-secondary" style={{ fontSize: '0.875rem', lineHeight: 1.6, marginTop: '0.5rem' }}>
                    Star any stock on its detail page to add it to your watchlist. Watchlisted stocks
                    appear on your dashboard with live prices so you can keep an eye on them without
                    having to search each time.
                </p>
            </div>

            <div className="panel mt-1">
                <h3>Notifications</h3>
                <p className="text-secondary" style={{ fontSize: '0.875rem', lineHeight: 1.6, marginTop: '0.5rem' }}>
                    The {link('Notifications', '/notifications')} page shows updates about your activity — order fills,
                    limit order triggers, and other account events. A badge on the bell icon in the
                    navbar tells you when you have unread notifications.
                </p>
            </div>

            <div className="panel mt-1">
                <h3>Account & Settings</h3>
                <p className="text-secondary" style={{ fontSize: '0.875rem', lineHeight: 1.6, marginTop: '0.5rem' }}>
                    Visit {link('Account', '/account')} to manage your profile. You can toggle between dark and
                    light themes using the switch in the top-right corner of the navbar. If you want a
                    fresh start, the account page has an option to reset your portfolio back to $100,000.
                </p>
            </div>
        </div>
    );
}
