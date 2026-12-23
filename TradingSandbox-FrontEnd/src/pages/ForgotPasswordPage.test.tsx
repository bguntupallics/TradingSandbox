import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import ForgotPasswordPage from './ForgotPasswordPage';

vi.mock('../services/auth', () => ({
    recoverAccount: vi.fn(),
    GOOGLE_LOGIN_URL: '/oauth2/authorize/google?mode=login',
}));

import { recoverAccount } from '../services/auth';

const mockRecover = vi.mocked(recoverAccount);

async function submit(password: string, confirmation = password) {
    render(<MemoryRouter><ForgotPasswordPage /></MemoryRouter>);
    await userEvent.type(screen.getByLabelText('Email'), 'a@example.com');
    await userEvent.type(screen.getByLabelText('Recovery Code'), 'AAAA-BBBB-CCCC-DDDD');
    await userEvent.type(screen.getByLabelText('New Password'), password);
    await userEvent.type(screen.getByLabelText('Confirm New Password'), confirmation);
    await userEvent.click(screen.getByRole('button', { name: 'Change Password' }));
}

describe('ForgotPasswordPage', () => {
    beforeEach(() => vi.clearAllMocks());

    it('sets a new password with a recovery code', async () => {
        mockRecover.mockResolvedValue(undefined);
        await submit('NewPassword1');
        expect(mockRecover).toHaveBeenCalledWith('a@example.com', 'AAAA-BBBB-CCCC-DDDD', 'NewPassword1');
        expect(await screen.findByText(/you can now log in/i)).toBeInTheDocument();
    });

    it('shows why a code was rejected', async () => {
        mockRecover.mockRejectedValue(new Error('Invalid email or recovery code'));
        await submit('NewPassword1');
        expect(await screen.findByText('Invalid email or recovery code')).toBeInTheDocument();
    });

    it('checks the password before using up a code', async () => {
        await submit('NewPassword1', 'Different1');
        expect(screen.getByText('Passwords do not match')).toBeInTheDocument();
        expect(mockRecover).not.toHaveBeenCalled();
    });
});
