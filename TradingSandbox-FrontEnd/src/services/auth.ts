import { API_BASE, fetchApi } from './api';

export interface AuthUser {
    id: number;
    username: string;
    email: string;
    firstName: string;
    lastName: string;
    emailVerified: boolean;
    cashBalance: number;
    themePreference: string;
    authProvider: string;
    profileComplete: boolean;
}

const OAUTH_BASE = `${API_BASE}/oauth2/authorize/google`;
export const GOOGLE_LOGIN_URL = `${OAUTH_BASE}?mode=login`;
export const GOOGLE_REGISTER_URL = `${OAUTH_BASE}?mode=register`;

/**
 * Login with email and password.
 * The server sets an httpOnly cookie — we don't handle the token.
 */
export async function login(email: string, password: string): Promise<void> {
    const res = await fetch(`${API_BASE}/api/auth/login`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ email, password }),
    });
    if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || 'Login failed');
    }
}

/**
 * Register a new account. Returns recovery codes, which can't be shown again.
 */
export async function register(
    email: string,
    password: string,
    firstName: string,
    lastName: string,
): Promise<string[]> {
    const res = await fetch(`${API_BASE}/api/auth/register`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ email, password, firstName, lastName }),
    });
    if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        const msg = body.error || body.errors?.join(', ') || 'Registration failed';
        throw new Error(msg);
    }
    const body = (await res.json()) as { codes: string[] | null };
    return body.codes ?? [];
}

/**
 * Check if the user is currently authenticated by calling /api/auth/me.
 * Returns user data if authenticated, null otherwise.
 */
export async function fetchCurrentUser(): Promise<AuthUser | null> {
    try {
        const res = await fetch(`${API_BASE}/api/auth/me`, {
            credentials: 'include',
        });
        if (!res.ok) return null;
        return (await res.json()) as AuthUser;
    } catch {
        return null;
    }
}

/**
 * Logout: call the server to clear the httpOnly cookie.
 */
export async function logout(): Promise<void> {
    await fetch(`${API_BASE}/api/auth/logout`, {
        method: 'POST',
        credentials: 'include',
    });
}

/**
 * Complete profile after Google OAuth registration (choose username).
 */
export async function completeProfile(username: string): Promise<void> {
    const res = await fetch(`${API_BASE}/api/account/complete-profile`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        credentials: 'include',
        body: JSON.stringify({ username }),
    });
    if (!res.ok) {
        const body = await res.json().catch(() => ({}));
        throw new Error(body.error || 'Failed to complete profile');
    }
}

/**
 * Set a new password using a recovery code.
 */
export async function recoverAccount(email: string, code: string, newPassword: string): Promise<void> {
    await fetchApi('/api/auth/recover', {
        method: 'POST',
        body: JSON.stringify({ email, code, newPassword }),
    });
}

/**
 * Change password. Signs out every other session.
 */
export async function changePassword(currentPassword: string, newPassword: string): Promise<void> {
    await fetchApi('/api/account/change-password', {
        method: 'POST',
        body: JSON.stringify({ currentPassword, newPassword }),
    });
}

export async function fetchRecoveryCodeCount(): Promise<number> {
    const { remaining } = await fetchApi<{ remaining: number }>('/api/account/recovery-codes');
    return remaining;
}

/**
 * Replace all recovery codes with new ones, which can't be shown again.
 */
export async function regenerateRecoveryCodes(currentPassword: string): Promise<string[]> {
    const { codes } = await fetchApi<{ codes: string[] }>('/api/account/recovery-codes', {
        method: 'POST',
        body: JSON.stringify({ currentPassword }),
    });
    return codes;
}
