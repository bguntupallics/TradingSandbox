import { useEffect, useRef } from 'react';
import { useTheme } from '../contexts/ThemeContext';
import { fetchWithJwt } from '../services/api';

export function ThemeToggle() {
    const { theme, toggleTheme } = useTheme();
    const toggleRef = useRef(toggleTheme);
    toggleRef.current = toggleTheme;

    // Sync initial theme from server (run once on mount)
    useEffect(() => {
        let cancelled = false;
        fetchWithJwt<string>('/api/account/theme')
            .then(serverTheme => {
                if (cancelled) return;
                const normalized = serverTheme.toLowerCase();
                const currentTheme = document.documentElement.classList.contains('dark') ? 'dark' : 'light';
                if (normalized !== currentTheme) {
                    toggleRef.current();
                }
            })
            .catch(err => console.error('Failed to load theme:', err));
        return () => { cancelled = true; };
    }, []);

    const handleClick = async () => {
        try {
            // flip on server
            await fetchWithJwt('/api/account/change-theme', {
                method: 'POST'
            });
            // then flip locally
            toggleTheme();
        } catch (err) {
            console.error('Failed to change theme:', err);
        }
    };

    return (
        <button
            onClick={handleClick}
            className="theme-toggle-btn"
        >
            {theme === 'dark' ? '🌙 Dark' : '☀️ Light'}
        </button>
    );
}
