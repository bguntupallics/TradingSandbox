import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import Login from './Login';

vi.mock('../services/auth', () => ({
    login: vi.fn(),
    GOOGLE_LOGIN_URL: 'http://localhost/oauth/google',
}));

const mockRefreshAuth = vi.fn();
const mockUseAuth = vi.fn();

vi.mock('../contexts/AuthContext', () => ({
    useAuth: () => mockUseAuth(),
}));

import { login } from '../services/auth';

const mockLogin = vi.mocked(login);

describe('Login page', () => {
    beforeEach(() => {
        vi.clearAllMocks();
        mockRefreshAuth.mockResolvedValue(undefined);
        mockUseAuth.mockReturnValue({
            user: null,
            loading: false,
            refreshAuth: mockRefreshAuth,
            logout: vi.fn(),
        });
    });

    const renderLogin = (initialEntries = ['/login']) => {
        render(
            <MemoryRouter initialEntries={initialEntries}>
                <Login />
            </MemoryRouter>
        );
    };

    it('renders login heading', () => {
        renderLogin();
        expect(screen.getByRole('heading', { name: /login/i })).toBeInTheDocument();
    });

    it('renders email and password inputs', () => {
        renderLogin();
        expect(screen.getByLabelText(/email/i)).toBeInTheDocument();
        expect(screen.getByLabelText(/password/i)).toBeInTheDocument();
    });

    it('renders submit button', () => {
        renderLogin();
        expect(screen.getByRole('button', { name: /log in/i })).toBeInTheDocument();
    });

    it('renders link to register page', () => {
        renderLogin();
        expect(screen.getByText(/register here/i)).toBeInTheDocument();
    });

    it('calls login function with email and password on form submit', async () => {
        mockLogin.mockResolvedValue(undefined);
        renderLogin();

        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.type(screen.getByLabelText(/password/i), 'Password1');
        await userEvent.click(screen.getByRole('button', { name: /log in/i }));

        expect(mockLogin).toHaveBeenCalledWith('user@example.com', 'Password1');
    });

    it('calls refreshAuth after successful login', async () => {
        mockLogin.mockResolvedValue(undefined);
        renderLogin();

        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.type(screen.getByLabelText(/password/i), 'Password1');
        await userEvent.click(screen.getByRole('button', { name: /log in/i }));

        await waitFor(() => {
            expect(mockRefreshAuth).toHaveBeenCalled();
        });
    });

    it('displays error message on failed login', async () => {
        mockLogin.mockRejectedValue(new Error('Invalid email or password'));
        renderLogin();

        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.type(screen.getByLabelText(/password/i), 'wrongpass');
        await userEvent.click(screen.getByRole('button', { name: /log in/i }));

        await waitFor(() => {
            expect(screen.getByText(/invalid email or password/i)).toBeInTheDocument();
        });
    });

    it('does not display error initially', () => {
        renderLogin();
        expect(screen.queryByText(/invalid email or password/i)).not.toBeInTheDocument();
    });

    it('disables submit button while submitting', async () => {
        mockLogin.mockImplementation(() => new Promise(() => {})); // never resolves
        renderLogin();

        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.type(screen.getByLabelText(/password/i), 'Password1');
        await userEvent.click(screen.getByRole('button', { name: /log in/i }));

        await waitFor(() => {
            expect(screen.getByRole('button', { name: /logging in/i })).toBeDisabled();
        });
    });
});
