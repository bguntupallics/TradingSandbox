import { useState } from 'react';
import { useNavigate, useLocation, Link, useSearchParams, Navigate } from 'react-router-dom';
import { login, resendVerification, GOOGLE_LOGIN_URL } from '../services/auth';
import { getErrorMessage } from '../services/api';
import { useAuth } from '../contexts/AuthContext';

export default function Login() {
    const [email, setEmail] = useState('');
    const [password, setPassword] = useState('');
    const [error, setError] = useState<string | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [showResend, setShowResend] = useState(false);
    const [resendSuccess, setResendSuccess] = useState(false);

    const navigate = useNavigate();
    const location = useLocation() as { state?: { from?: string } };
    const from = location.state?.from || '/dashboard';
    const { user, refreshAuth } = useAuth();
    const [searchParams] = useSearchParams();

    const verified = searchParams.get('verified') === 'true';
    const registered = searchParams.get('registered') === 'true';
    const oauthError = searchParams.get('error');

    // If already logged in, redirect
    if (user) {
        return <Navigate to="/dashboard" replace />;
    }

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);
        setShowResend(false);
        setResendSuccess(false);
        setIsSubmitting(true);
        try {
            await login(email, password);
            await refreshAuth();
            navigate(from, { replace: true });
        } catch (err) {
            const msg = getErrorMessage(err);
            if (msg === 'Email not verified') {
                setError('Your email is not verified yet. Please check your inbox.');
                setShowResend(true);
            } else {
                setError(msg || 'Invalid email or password');
            }
        } finally {
            setIsSubmitting(false);
        }
    };

    const handleResend = async () => {
        try {
            await resendVerification(email);
            setResendSuccess(true);
        } catch (err) {
            setError(getErrorMessage(err));
        }
    };

    return (
        <div className="auth-page">
            <div className="auth-card">
                <h1>Login</h1>

                {verified && (
                    <div className="auth-alert success">
                        Email verified successfully! You can now log in.
                    </div>
                )}

                {registered && (
                    <div className="auth-alert success">
                        Account created! Please check your email to verify your account, then log in.
                    </div>
                )}

                {oauthError && <div className="auth-alert error">{oauthError}</div>}
                {error && (
                    <div className="auth-alert error">
                        {error}
                        {error === 'Invalid email or password' && (
                            <span style={{ display: 'block', marginTop: '0.25rem', fontSize: '0.85rem' }}>
                                Don't have an account? <Link to="/register" style={{ color: 'inherit', textDecoration: 'underline' }}>Register here</Link>
                            </span>
                        )}
                    </div>
                )}

                {showResend && !resendSuccess && (
                    <button
                        type="button"
                        onClick={handleResend}
                        className="resend-link"
                    >
                        Resend verification email
                    </button>
                )}
                {resendSuccess && (
                    <div className="auth-alert success">
                        Verification email sent! Check your inbox.
                    </div>
                )}

                <form onSubmit={handleSubmit} className="auth-form">
                    <div className="form-group">
                        <label htmlFor="login-email">Email</label>
                        <input
                            id="login-email"
                            type="email"
                            value={email}
                            onChange={e => setEmail(e.target.value)}
                            required
                        />
                    </div>
                    <div className="form-group">
                        <label htmlFor="login-password">Password</label>
                        <input
                            id="login-password"
                            type="password"
                            value={password}
                            onChange={e => setPassword(e.target.value)}
                            required
                        />
                    </div>
                    <button type="submit" disabled={isSubmitting}>
                        {isSubmitting ? 'Logging in...' : 'Log In'}
                    </button>
                </form>

                <div className="auth-divider">
                    <span>or</span>
                </div>

                <a href={GOOGLE_LOGIN_URL} className="google-btn">
                    <svg viewBox="0 0 24 24" width="20" height="20">
                        <path d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z" fill="#4285F4"/>
                        <path d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" fill="#34A853"/>
                        <path d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" fill="#FBBC05"/>
                        <path d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" fill="#EA4335"/>
                    </svg>
                    Sign in with Google
                </a>

                <p className="auth-footer">
                    <Link to="/forgot-password">Forgot password?</Link>
                </p>
                <p className="auth-footer">
                    Don't have an account? <Link to="/register">Register here</Link>
                </p>
            </div>
        </div>
    );
}
