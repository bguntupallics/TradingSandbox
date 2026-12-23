import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import Register from './Register';

const mockNavigate = vi.fn();

vi.mock('react-router-dom', async () => {
    const actual = await vi.importActual('react-router-dom');
    return {
        ...actual,
        useNavigate: () => mockNavigate,
    };
});

vi.mock('../services/auth', () => ({
    register: vi.fn(),
    login: vi.fn(),
    GOOGLE_REGISTER_URL: 'http://localhost/oauth/google/register',
}));

vi.mock('../contexts/AuthContext', () => ({
    useAuth: () => ({
        refreshAuth: vi.fn().mockResolvedValue(undefined),
    }),
}));

import { register, login } from '../services/auth';

const mockRegister = vi.mocked(register);
const mockLogin = vi.mocked(login);

describe('Register page', () => {
    beforeEach(() => {
        vi.clearAllMocks();
    });

    const renderRegister = () => {
        render(
            <MemoryRouter initialEntries={['/register']}>
                <Register />
            </MemoryRouter>
        );
    };

    it('renders register heading', () => {
        renderRegister();
        expect(screen.getByRole('heading', { name: /register/i })).toBeInTheDocument();
    });

    it('renders email input on first step', () => {
        renderRegister();
        expect(screen.getByLabelText(/email/i)).toBeInTheDocument();
    });

    it('renders link to login page', () => {
        renderRegister();
        expect(screen.getByText(/log in here/i)).toBeInTheDocument();
    });

    it('advances to details step after entering email', async () => {
        renderRegister();

        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.click(screen.getByRole('button', { name: /continue/i }));

        expect(screen.getByLabelText(/first name/i)).toBeInTheDocument();
        expect(screen.getByLabelText(/last name/i)).toBeInTheDocument();
        expect(screen.getByLabelText(/^password$/i)).toBeInTheDocument();
        expect(screen.getByLabelText(/confirm password/i)).toBeInTheDocument();
    });

    it('shows password strength indicator', async () => {
        renderRegister();
        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.click(screen.getByRole('button', { name: /continue/i }));

        const passwordInput = screen.getByLabelText(/^password$/i);

        await userEvent.type(passwordInput, 'short');
        expect(screen.getByText(/too short/i)).toBeInTheDocument();

        await userEvent.clear(passwordInput);
        await userEvent.type(passwordInput, 'longpassword');
        expect(screen.getByText(/weak/i)).toBeInTheDocument();

        await userEvent.clear(passwordInput);
        await userEvent.type(passwordInput, 'Longpass1');
        expect(screen.getByText(/good/i)).toBeInTheDocument();

        await userEvent.clear(passwordInput);
        await userEvent.type(passwordInput, 'VeryLongPass12');
        expect(screen.getByText(/strong/i)).toBeInTheDocument();
    });

    it('shows password mismatch indicator', async () => {
        renderRegister();
        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.click(screen.getByRole('button', { name: /continue/i }));

        await userEvent.type(screen.getByLabelText(/^password$/i), 'Password1');
        await userEvent.type(screen.getByLabelText(/confirm password/i), 'Different1');

        expect(screen.getByText(/passwords do not match/i)).toBeInTheDocument();
    });

    it('shows error when passwords do not match on submit', async () => {
        renderRegister();
        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.click(screen.getByRole('button', { name: /continue/i }));

        await userEvent.type(screen.getByLabelText(/first name/i), 'John');
        await userEvent.type(screen.getByLabelText(/last name/i), 'Doe');
        await userEvent.type(screen.getByLabelText(/^password$/i), 'Password1');
        await userEvent.type(screen.getByLabelText(/confirm password/i), 'Password2');
        await userEvent.click(screen.getByRole('button', { name: /register/i }));

        await waitFor(() => {
            expect(screen.getAllByText(/passwords do not match/i).length).toBeGreaterThanOrEqual(1);
        });
        expect(mockRegister).not.toHaveBeenCalled();
    });

    it('shows error when password lacks uppercase on submit', async () => {
        renderRegister();
        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.click(screen.getByRole('button', { name: /continue/i }));

        await userEvent.type(screen.getByLabelText(/first name/i), 'John');
        await userEvent.type(screen.getByLabelText(/last name/i), 'Doe');
        await userEvent.type(screen.getByLabelText(/^password$/i), 'password1');
        await userEvent.type(screen.getByLabelText(/confirm password/i), 'password1');
        await userEvent.click(screen.getByRole('button', { name: /register/i }));

        await waitFor(() => {
            expect(screen.getByText(/at least one uppercase/i)).toBeInTheDocument();
        });
        expect(mockRegister).not.toHaveBeenCalled();
    });

    it('shows error when password lacks number on submit', async () => {
        renderRegister();
        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.click(screen.getByRole('button', { name: /continue/i }));

        await userEvent.type(screen.getByLabelText(/first name/i), 'John');
        await userEvent.type(screen.getByLabelText(/last name/i), 'Doe');
        await userEvent.type(screen.getByLabelText(/^password$/i), 'Passwordd');
        await userEvent.type(screen.getByLabelText(/confirm password/i), 'Passwordd');
        await userEvent.click(screen.getByRole('button', { name: /register/i }));

        await waitFor(() => {
            expect(screen.getByText(/at least one number/i)).toBeInTheDocument();
        });
        expect(mockRegister).not.toHaveBeenCalled();
    });

    it('registers, logs in, and shows recovery codes before the dashboard', async () => {
        mockRegister.mockResolvedValue(['AAAA-BBBB-CCCC-DDDD']);
        mockLogin.mockResolvedValue(undefined);
        renderRegister();

        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.click(screen.getByRole('button', { name: /continue/i }));

        await userEvent.type(screen.getByLabelText(/first name/i), 'John');
        await userEvent.type(screen.getByLabelText(/last name/i), 'Doe');
        await userEvent.type(screen.getByLabelText(/^password$/i), 'Password1');
        await userEvent.type(screen.getByLabelText(/confirm password/i), 'Password1');
        await userEvent.click(screen.getByRole('button', { name: /register/i }));

        await waitFor(() => {
            expect(mockRegister).toHaveBeenCalledWith('user@example.com', 'Password1', 'John', 'Doe');
        });

        await waitFor(() => {
            expect(mockLogin).toHaveBeenCalledWith('user@example.com', 'Password1');
        });

        expect(await screen.findByText('AAAA-BBBB-CCCC-DDDD')).toBeInTheDocument();
        const continueButton = screen.getByRole('button', { name: /continue/i });
        expect(continueButton).toBeDisabled();
        expect(mockNavigate).not.toHaveBeenCalled();

        await userEvent.click(screen.getByLabelText(/saved these codes/i));
        await userEvent.click(continueButton);
        await waitFor(() => expect(mockNavigate).toHaveBeenCalledWith('/dashboard', { replace: true }));
    });

    it('displays error on failed registration', async () => {
        mockRegister.mockRejectedValue(new Error('Email already in use'));
        renderRegister();

        await userEvent.type(screen.getByLabelText(/email/i), 'existing@example.com');
        await userEvent.click(screen.getByRole('button', { name: /continue/i }));

        await userEvent.type(screen.getByLabelText(/first name/i), 'John');
        await userEvent.type(screen.getByLabelText(/last name/i), 'Doe');
        await userEvent.type(screen.getByLabelText(/^password$/i), 'Password1');
        await userEvent.type(screen.getByLabelText(/confirm password/i), 'Password1');
        await userEvent.click(screen.getByRole('button', { name: /register/i }));

        await waitFor(() => {
            expect(screen.getByText(/already exists/i)).toBeInTheDocument();
        });
    });

    it('does not display error initially', () => {
        renderRegister();
        expect(screen.queryByText(/registration failed/i)).not.toBeInTheDocument();
    });

    it('disables button while submitting', async () => {
        mockRegister.mockImplementation(() => new Promise(() => {}));
        renderRegister();

        await userEvent.type(screen.getByLabelText(/email/i), 'user@example.com');
        await userEvent.click(screen.getByRole('button', { name: /continue/i }));

        await userEvent.type(screen.getByLabelText(/first name/i), 'John');
        await userEvent.type(screen.getByLabelText(/last name/i), 'Doe');
        await userEvent.type(screen.getByLabelText(/^password$/i), 'Password1');
        await userEvent.type(screen.getByLabelText(/confirm password/i), 'Password1');
        await userEvent.click(screen.getByRole('button', { name: /register/i }));

        await waitFor(() => {
            expect(screen.getByRole('button', { name: /creating account/i })).toBeDisabled();
        });
    });
});
