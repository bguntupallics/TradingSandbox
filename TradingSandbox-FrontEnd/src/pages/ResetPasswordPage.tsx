import { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { fetchApi, getErrorMessage } from '../services/api';

export default function ResetPasswordPage() {
    const [searchParams] = useSearchParams();
    const token = searchParams.get('token') || '';

    const [password, setPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [success, setSuccess] = useState(false);
    const [error, setError] = useState<string | null>(null);

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);

        if (password !== confirmPassword) {
            setError('Passwords do not match.');
            return;
        }

        if (password.length < 8) {
            setError('Password must be at least 8 characters.');
            return;
        }

        if (!token) {
            setError('Invalid or missing reset token.');
            return;
        }

        setIsSubmitting(true);

        try {
            await fetchApi('/api/auth/reset-password', {
                method: 'POST',
                body: JSON.stringify({ token, newPassword: password }),
            });
            setSuccess(true);
        } catch (err) {
            setError(getErrorMessage(err));
        } finally {
            setIsSubmitting(false);
        }
    };

    return (
        <div className="auth-page">
            <div className="auth-card">
                <h1>Reset Password</h1>

                {success ? (
                    <div>
                        <div className="auth-alert success">
                            Your password has been reset successfully!
                        </div>
                        <p className="auth-footer" style={{ marginTop: '1.5rem' }}>
                            <Link to="/login">Go to Login</Link>
                        </p>
                    </div>
                ) : (
                    <div>
                        {error && <div className="auth-alert error">{error}</div>}

                        {!token && (
                            <div className="auth-alert error">
                                No reset token found. Please use the link from your email.
                            </div>
                        )}

                        <form onSubmit={handleSubmit} className="auth-form">
                            <div className="form-group">
                                <label htmlFor="reset-password">
                                    New Password
                                </label>
                                <input
                                    id="reset-password"
                                    type="password"
                                    value={password}
                                    onChange={(e) =>
                                        setPassword(e.target.value)
                                    }
                                    placeholder="At least 8 characters"
                                    required
                                    minLength={8}
                                />
                            </div>
                            <div className="form-group">
                                <label htmlFor="reset-confirm-password">
                                    Confirm Password
                                </label>
                                <input
                                    id="reset-confirm-password"
                                    type="password"
                                    value={confirmPassword}
                                    onChange={(e) =>
                                        setConfirmPassword(e.target.value)
                                    }
                                    placeholder="Confirm your new password"
                                    required
                                    minLength={8}
                                />
                            </div>
                            <button
                                type="submit"
                                disabled={isSubmitting || !token}
                            >
                                {isSubmitting
                                    ? 'Resetting...'
                                    : 'Reset Password'}
                            </button>
                        </form>

                        <p className="auth-footer">
                            <Link to="/login">Back to Login</Link>
                        </p>
                    </div>
                )}
            </div>
        </div>
    );
}
