import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { ThemeToggle } from './ThemeToggle';

// Mock dependencies
vi.mock('../contexts/ThemeContext', () => ({
    useTheme: vi.fn(),
}));

vi.mock('../services/api', () => ({
    fetchApi: vi.fn(),
}));

import { useTheme } from '../contexts/ThemeContext';
import { fetchApi } from '../services/api';

const mockUseTheme = vi.mocked(useTheme);
const mockFetchApi = vi.mocked(fetchApi);

describe('ThemeToggle', () => {
    const mockSetTheme = vi.fn();

    beforeEach(() => {
        vi.clearAllMocks();
    });

    it('renders light theme button text when theme is light', () => {
        mockUseTheme.mockReturnValue({ theme: 'light', resolvedTheme: 'light', setTheme: mockSetTheme });
        mockFetchApi.mockResolvedValue('light');

        render(<ThemeToggle />);

        expect(screen.getByRole('button')).toHaveTextContent('Light');
    });

    it('renders dark theme button text when theme is dark', () => {
        mockUseTheme.mockReturnValue({ theme: 'dark', resolvedTheme: 'dark', setTheme: mockSetTheme });
        mockFetchApi.mockResolvedValue('dark');

        render(<ThemeToggle />);

        expect(screen.getByRole('button')).toHaveTextContent('Dark');
    });

    it('renders system theme button text when theme is system', () => {
        mockUseTheme.mockReturnValue({ theme: 'system', resolvedTheme: 'dark', setTheme: mockSetTheme });
        mockFetchApi.mockResolvedValue('system');

        render(<ThemeToggle />);

        expect(screen.getByRole('button')).toHaveTextContent('System');
    });

    it('calls API with next theme on click (system → light)', async () => {
        mockUseTheme.mockReturnValue({ theme: 'system', resolvedTheme: 'dark', setTheme: mockSetTheme });
        mockFetchApi.mockResolvedValue('system');

        render(<ThemeToggle />);

        await userEvent.click(screen.getByRole('button'));

        expect(mockFetchApi).toHaveBeenCalledWith('/api/account/change-theme', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ theme: 'LIGHT' }),
        });
    });

    it('calls setTheme after successful API call on click', async () => {
        mockUseTheme.mockReturnValue({ theme: 'light', resolvedTheme: 'light', setTheme: mockSetTheme });
        mockFetchApi.mockResolvedValue('light');

        render(<ThemeToggle />);

        await userEvent.click(screen.getByRole('button'));

        await waitFor(() => {
            expect(mockSetTheme).toHaveBeenCalledWith('dark');
        });
    });

    it('does not crash when API change-theme fails on click', async () => {
        mockUseTheme.mockReturnValue({ theme: 'light', resolvedTheme: 'light', setTheme: mockSetTheme });
        mockFetchApi
            .mockResolvedValueOnce('light') // useEffect
            .mockRejectedValueOnce(new Error('Network error')); // click

        const consoleSpy = vi.spyOn(console, 'error').mockImplementation(() => {});

        render(<ThemeToggle />);

        await userEvent.click(screen.getByRole('button'));

        // Should not crash
        consoleSpy.mockRestore();
    });
});
