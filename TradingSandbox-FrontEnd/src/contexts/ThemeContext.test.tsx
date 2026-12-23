import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ThemeProvider, useTheme } from './ThemeContext';

// Test component that uses the theme context
function ThemeConsumer() {
    const { theme, resolvedTheme, setTheme } = useTheme();
    return (
        <div>
            <span data-testid="theme">{theme}</span>
            <span data-testid="resolved">{resolvedTheme}</span>
            <button onClick={() => setTheme('light')}>Light</button>
            <button onClick={() => setTheme('dark')}>Dark</button>
            <button onClick={() => setTheme('system')}>System</button>
        </div>
    );
}

describe('ThemeContext', () => {
    beforeEach(() => {
        localStorage.clear();
        document.documentElement.classList.remove('dark');
    });

    it('defaults to system theme when no localStorage value', () => {
        window.matchMedia = vi.fn().mockImplementation((query) => ({
            matches: false,
            media: query,
            addEventListener: vi.fn(),
            removeEventListener: vi.fn(),
            dispatchEvent: vi.fn(),
        }));

        render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );

        expect(screen.getByTestId('theme').textContent).toBe('system');
    });

    it('reads theme from localStorage on mount', () => {
        localStorage.setItem('theme', 'dark');

        window.matchMedia = vi.fn().mockImplementation((query) => ({
            matches: false,
            media: query,
            addEventListener: vi.fn(),
            removeEventListener: vi.fn(),
            dispatchEvent: vi.fn(),
        }));

        render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );

        expect(screen.getByTestId('theme').textContent).toBe('dark');
    });

    it('resolves system theme using OS dark mode preference', () => {
        window.matchMedia = vi.fn().mockImplementation((query) => ({
            matches: query === '(prefers-color-scheme: dark)',
            media: query,
            addEventListener: vi.fn(),
            removeEventListener: vi.fn(),
            dispatchEvent: vi.fn(),
        }));

        render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );

        expect(screen.getByTestId('theme').textContent).toBe('system');
        expect(screen.getByTestId('resolved').textContent).toBe('dark');
    });

    it('sets theme to light explicitly', async () => {
        localStorage.setItem('theme', 'dark');

        window.matchMedia = vi.fn().mockImplementation((query) => ({
            matches: false,
            media: query,
            addEventListener: vi.fn(),
            removeEventListener: vi.fn(),
            dispatchEvent: vi.fn(),
        }));

        render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );

        await userEvent.click(screen.getByText('Light'));

        expect(screen.getByTestId('theme').textContent).toBe('light');
    });

    it('persists theme to localStorage on change', async () => {
        window.matchMedia = vi.fn().mockImplementation((query) => ({
            matches: false,
            media: query,
            addEventListener: vi.fn(),
            removeEventListener: vi.fn(),
            dispatchEvent: vi.fn(),
        }));

        render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );

        await userEvent.click(screen.getByText('Dark'));

        expect(localStorage.getItem('theme')).toBe('dark');
    });

    // global.css defines the dark palette on :root and the light palette under
    // `.dark`, so the class is present only for the light theme.
    it('toggles the light-palette class on document.documentElement', async () => {
        window.matchMedia = vi.fn().mockImplementation((query) => ({
            matches: false,
            media: query,
            addEventListener: vi.fn(),
            removeEventListener: vi.fn(),
            dispatchEvent: vi.fn(),
        }));

        render(
            <ThemeProvider>
                <ThemeConsumer />
            </ThemeProvider>
        );

        await userEvent.click(screen.getByText('Light'));
        expect(document.documentElement.classList.contains('dark')).toBe(true);

        await userEvent.click(screen.getByText('Dark'));
        expect(document.documentElement.classList.contains('dark')).toBe(false);
    });
});
