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

    it('renders current theme label on toggle button', () => {
        mockUseTheme.mockReturnValue({ theme: 'light', resolvedTheme: 'light', setTheme: mockSetTheme });
        mockFetchApi.mockResolvedValue('light');

        render(<ThemeToggle />);

        expect(screen.getByRole('button', { name: /light/i })).toBeTruthy();
    });

    it('renders system label when theme is system', () => {
        mockUseTheme.mockReturnValue({ theme: 'system', resolvedTheme: 'dark', setTheme: mockSetTheme });
        mockFetchApi.mockResolvedValue('system');

        render(<ThemeToggle />);

        expect(screen.getByRole('button', { name: /system/i })).toBeTruthy();
    });

    it('opens dropdown on click and shows all options', async () => {
        mockUseTheme.mockReturnValue({ theme: 'light', resolvedTheme: 'light', setTheme: mockSetTheme });
        mockFetchApi.mockResolvedValue('light');

        render(<ThemeToggle />);

        await userEvent.click(screen.getByRole('button', { name: /light/i }));

        expect(screen.getByText('System')).toBeTruthy();
        expect(screen.getByText('Dark')).toBeTruthy();
    });

    it('calls API with selected theme on dropdown item click', async () => {
        mockUseTheme.mockReturnValue({ theme: 'light', resolvedTheme: 'light', setTheme: mockSetTheme });
        mockFetchApi.mockResolvedValue('light');

        render(<ThemeToggle />);

        await userEvent.click(screen.getByRole('button', { name: /light/i }));
        await userEvent.click(screen.getByText('Dark'));

        expect(mockFetchApi).toHaveBeenCalledWith('/api/account/change-theme', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ theme: 'DARK' }),
        });
    });

    it('calls setTheme after successful API call', async () => {
        mockUseTheme.mockReturnValue({ theme: 'light', resolvedTheme: 'light', setTheme: mockSetTheme });
        mockFetchApi.mockResolvedValue('light');

        render(<ThemeToggle />);

        await userEvent.click(screen.getByRole('button', { name: /light/i }));
        await userEvent.click(screen.getByText('Dark'));

        await waitFor(() => {
            expect(mockSetTheme).toHaveBeenCalledWith('dark');
        });
    });

    it('does not crash when API change-theme fails', async () => {
        mockUseTheme.mockReturnValue({ theme: 'light', resolvedTheme: 'light', setTheme: mockSetTheme });
        mockFetchApi
            .mockResolvedValueOnce('light') // useEffect
            .mockRejectedValueOnce(new Error('Network error')); // click

        const consoleSpy = vi.spyOn(console, 'error').mockImplementation(() => {});

        render(<ThemeToggle />);

        await userEvent.click(screen.getByRole('button', { name: /light/i }));
        await userEvent.click(screen.getByText('Dark'));

        // Should not crash
        consoleSpy.mockRestore();
    });
});
