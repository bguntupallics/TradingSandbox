import { useState } from 'react';
import { useNavigate, useLocation, Link, useSearchParams, Navigate } from 'react-router-dom';
import { login, GOOGLE_LOGIN_URL } from '../services/auth';
import { getErrorMessage } from '../services/api';
import { useAuth } from '../contexts/AuthContext';
import GoogleIcon from '../components/GoogleIcon';

export default function Login() {
    const [email, setEmail] = useState('');
    const [password, setPassword] = useState('');
    const [error, setError] = useState<string | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);

    const navigate = useNavigate();
    const location = useLocation() as { state?: { from?: string } };
    const from = location.state?.from || '/dashboard';
    const { user, refreshAuth } = useAuth();
    const [searchParams] = useSearchParams();

    const oauthError = searchParams.get('error');

    // If already logged in, redirect
    if (user) {
        return <Navigate to="/dashboard" replace />;
    }

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);
        setIsSubmitting(true);
        try {
            await login(email, password);
            await refreshAuth();
            navigate(from, { replace: true });
        } catch (err) {
            const msg = getErrorMessage(err);
            setError(msg || 'Invalid email or password');
        } finally {
            setIsSubmitting(false);
        }
    };

    return (
        <div className="auth-page">
            <div className="auth-card">
                <h1>Login</h1>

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
                    <GoogleIcon />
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
