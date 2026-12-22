import { useEffect, useRef } from 'react';
import { useTheme } from '../contexts/ThemeContext';
import { fetchApi } from '../services/api';

type Theme = 'light' | 'dark' | 'system'

const CYCLE: Theme[] = ['system', 'light', 'dark'];
const LABELS: Record<Theme, string> = {
    system: 'System',
    light: 'Light',
    dark: 'Dark',
};
const ICONS: Record<Theme, string> = {
    system: '\uD83D\uDCBB',
    light: '\u2600\uFE0F',
    dark: '\uD83C\uDF19',
};

export function ThemeToggle() {
    const { theme, setTheme } = useTheme();
    const setThemeRef = useRef(setTheme);
    setThemeRef.current = setTheme;

    // Sync initial theme from server (run once on mount)
    useEffect(() => {
        let cancelled = false;
        fetchApi<string>('/api/account/theme')
            .then(serverTheme => {
                if (cancelled) return;
                const normalized = serverTheme.toLowerCase() as Theme;
                if (normalized === 'system' || normalized === 'light' || normalized === 'dark') {
                    setThemeRef.current(normalized);
                }
            })
            .catch(err => console.error('Failed to load theme:', err));
        return () => { cancelled = true; };
    }, []);

    const handleClick = async () => {
        const idx = CYCLE.indexOf(theme);
        const next = CYCLE[(idx + 1) % CYCLE.length];
        try {
            await fetchApi('/api/account/change-theme', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ theme: next.toUpperCase() }),
            });
            setTheme(next);
        } catch (err) {
            console.error('Failed to change theme:', err);
        }
    };

    return (
        <button
            onClick={handleClick}
            className="theme-toggle-btn"
        >
            {ICONS[theme]} {LABELS[theme]}
        </button>
    );
}
