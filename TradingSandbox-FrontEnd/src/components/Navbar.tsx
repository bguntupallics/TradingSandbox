import { useState, useEffect } from 'react';
import { NavLink } from 'react-router-dom'
import {
    Home,
    User,
    Search,
    Bell,
    HelpCircle
} from 'lucide-react';
import { ThemeToggle } from './ThemeToggle.tsx';
import { fetchUnreadCount } from '../services/api';

export function Navbar() {
    const [unreadCount, setUnreadCount] = useState(0);

    useEffect(() => {
        fetchUnreadCount()
            .then(setUnreadCount)
            .catch(() => {});

        // Poll every 30 seconds
        const interval = setInterval(() => {
            fetchUnreadCount()
                .then(setUnreadCount)
                .catch(() => {});
        }, 30000);

        return () => clearInterval(interval);
    }, []);

    return (
        <nav className="navbar">
            {/* Left: Logo (optional) */}
            <div className="navbar-logo">
                <NavLink to="/">
                    <img
                        src="/logo.svg"
                        alt="TradingSandbox"
                        className="logo-img"
                    />
                </NavLink>
            </div>

            {/* Center: nav items */}
            <ul className="navbar-nav">
                <li>
                    <NavLink to="/" end className="nav-item">
                        <Home className="nav-icon"/>
                        <span className="nav-label">Home</span>
                    </NavLink>
                </li>

                <li>
                    <NavLink to="/search" className="nav-item">
                        <Search className="nav-icon"/>
                        <span className="nav-label">Search</span>
                    </NavLink>
                </li>

                <li>
                    <NavLink to="/notifications" className="nav-item notification-nav-item">
                        <Bell className="nav-icon"/>
                        <span className="nav-label">Notifications</span>
                        {unreadCount > 0 && (
                            <span className="notification-badge">
                                {unreadCount > 99 ? '99+' : unreadCount}
                            </span>
                        )}
                    </NavLink>
                </li>

                <li>
                    <NavLink to="/account" className="nav-item">
                        <User className="nav-icon"/>
                        <span className="nav-label">Account</span>
                    </NavLink>
                </li>

                <li>
                    <NavLink to="/help" className="nav-item">
                        <HelpCircle className="nav-icon"/>
                        <span className="nav-label">Help</span>
                    </NavLink>
                </li>
            </ul>

            {/* Right: Theme toggle */}
            <div className="navbar-controls">
                <ThemeToggle/>
            </div>
        </nav>
    )
}
