import { useState } from 'react';
import { Link } from 'react-router-dom';
import '../styles/global.css';

const API_BASE = import.meta.env.VITE_API_BASE || '';

export default function ForgotPasswordPage() {
    const [email, setEmail] = useState('');
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [submitted, setSubmitted] = useState(false);
    const [error, setError] = useState<string | null>(null);

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);
        setIsSubmitting(true);

        try {
            const res = await fetch(`${API_BASE}/api/auth/forgot-password`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ email }),
            });

            if (!res.ok) {
                const text = await res.text();
                try {
                    const json = JSON.parse(text);
                    throw new Error(json.error || json.message || text);
                } catch (parseErr) {
                    if (parseErr instanceof Error && parseErr.message !== text) throw parseErr;
                    throw new Error(text || res.statusText);
                }
            }

            setSubmitted(true);
        } catch (err) {
            setError((err as Error).message);
        } finally {
            setIsSubmitting(false);
        }
    };

    return (
        <div className="auth-page">
            <div className="auth-card">
                <h1>Forgot Password</h1>

                {submitted ? (
                    <div>
                        <div className="auth-alert success">
                            If an account with that email exists, you will receive a password reset link shortly.
                        </div>
                        <p className="auth-footer" style={{ marginTop: '1.5rem' }}>
                            <Link to="/login">Back to Login</Link>
                        </p>
                    </div>
                ) : (
                    <div>
                        <p
                            className="text-secondary"
                            style={{
                                textAlign: 'center',
                                marginBottom: '1.25rem',
                                fontSize: '0.9rem',
                            }}
                        >
                            Enter your email address and we will send you a link to reset your password.
                        </p>

                        {error && <div className="auth-alert error">{error}</div>}

                        <form onSubmit={handleSubmit} className="auth-form">
                            <div className="form-group">
                                <label htmlFor="forgot-email">Email</label>
                                <input
                                    id="forgot-email"
                                    type="email"
                                    value={email}
                                    onChange={(e) => setEmail(e.target.value)}
                                    placeholder="you@example.com"
                                    required
                                />
                            </div>
                            <button type="submit" disabled={isSubmitting}>
                                {isSubmitting
                                    ? 'Sending...'
                                    : 'Send Reset Link'}
                            </button>
                        </form>

                        <p className="auth-footer">
                            Remember your password?{' '}
                            <Link to="/login">Log in</Link>
                        </p>
                    </div>
                )}
            </div>
        </div>
    );
}
