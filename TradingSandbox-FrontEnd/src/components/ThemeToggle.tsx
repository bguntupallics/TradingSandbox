import { useState, useEffect, useRef } from 'react';
import { Sun, Moon, Monitor } from 'lucide-react';
import { useTheme } from '../contexts/ThemeContext';
import { fetchApi } from '../services/api';

type Theme = 'system' | 'light' | 'dark'

const OPTIONS: { value: Theme; label: string; Icon: typeof Sun }[] = [
    { value: 'system', label: 'System', Icon: Monitor },
    { value: 'light', label: 'Light', Icon: Sun },
    { value: 'dark', label: 'Dark', Icon: Moon },
];

export function ThemeToggle() {
    const { theme, setTheme } = useTheme();
    const [open, setOpen] = useState(false);
    const ref = useRef<HTMLDivElement>(null);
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

    // Close dropdown when clicking outside
    useEffect(() => {
        if (!open) return;
        const handleClickOutside = (e: MouseEvent) => {
            if (ref.current && !ref.current.contains(e.target as Node)) {
                setOpen(false);
            }
        };
        document.addEventListener('mousedown', handleClickOutside);
        return () => document.removeEventListener('mousedown', handleClickOutside);
    }, [open]);

    const handleSelect = async (value: Theme) => {
        setOpen(false);
        if (value === theme) return;
        try {
            await fetchApi('/api/account/change-theme', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ theme: value.toUpperCase() }),
            });
            setTheme(value);
        } catch (err) {
            console.error('Failed to change theme:', err);
        }
    };

    const current = OPTIONS.find(o => o.value === theme)!;
    const CurrentIcon = current.Icon;

    return (
        <div className="theme-dropdown" ref={ref}>
            <button
                onClick={() => setOpen(!open)}
                className="theme-toggle-btn"
            >
                <CurrentIcon size={14} />
                <span>{current.label}</span>
            </button>
            {open && (
                <div className="theme-dropdown-menu">
                    {OPTIONS.map(({ value, label, Icon }) => (
                        <button
                            key={value}
                            className={`theme-dropdown-item ${value === theme ? 'active' : ''}`}
                            onClick={() => handleSelect(value)}
                        >
                            <Icon size={14} />
                            <span>{label}</span>
                        </button>
                    ))}
                </div>
            )}
        </div>
    );
}
