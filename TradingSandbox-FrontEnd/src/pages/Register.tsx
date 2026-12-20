import React, { useState } from 'react';
import { Link, useSearchParams, useNavigate } from 'react-router-dom';
import { register, resendVerification, GOOGLE_REGISTER_URL } from '../services/auth';

function getPasswordStrength(pw: string): { label: string; color: string } {
    if (pw.length < 8) return { label: 'Too short', color: '#cc0000' };
    const hasUpper = /[A-Z]/.test(pw);
    const hasNumber = /[0-9]/.test(pw);
    if (!hasUpper || !hasNumber) return { label: 'Weak', color: '#cc6600' };
    if (pw.length >= 12) return { label: 'Strong', color: '#009900' };
    return { label: 'Good', color: '#339900' };
}

type Step = 'email' | 'details' | 'done';

export default function Register() {
    const [step, setStep] = useState<Step>('email');
    const [email, setEmail] = useState('');
    const [password, setPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    const [firstName, setFirstName] = useState('');
    const [lastName, setLastName] = useState('');
    const [error, setError] = useState<string | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [resendSuccess, setResendSuccess] = useState(false);
    const navigate = useNavigate();
    const [searchParams] = useSearchParams();
    const oauthError = searchParams.get('error');

    const strength = getPasswordStrength(password);

    const handleEmailSubmit = (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);
        if (!email.trim()) {
            setError('Email is required');
            return;
        }
        setStep('details');
    };

    const handleDetailsSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);

        if (password !== confirmPassword) {
            setError('Passwords do not match');
            return;
        }
        if (password.length < 8) {
            setError('Password must be at least 8 characters');
            return;
        }
        if (!/[A-Z]/.test(password)) {
            setError('Password must contain at least one uppercase letter');
            return;
        }
        if (!/[0-9]/.test(password)) {
            setError('Password must contain at least one number');
            return;
        }

        setIsSubmitting(true);
        try {
            await register(email, password, firstName, lastName);
            navigate('/login?registered=true');
        } catch (err) {
            const msg = (err as Error).message;
            if (msg === 'Email already in use') {
                setError('An account with this email already exists. Try logging in instead.');
            } else {
                setError(msg);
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
            setError((err as Error).message);
        }
    };

    if (step === 'done') {
        return (
            <div className="auth-page">
                <div className="auth-card" style={{ textAlign: 'center' }}>
                    <h1>Check Your Email</h1>
                    <p style={{ marginTop: '0.5rem' }}>
                        We've sent a verification link to <strong>{email}</strong>.
                    </p>
                    <p className="text-secondary" style={{ marginTop: '0.5rem', fontSize: '0.9rem' }}>
                        Click the link in the email to verify your account, then come back to log in.
                    </p>
                    {!resendSuccess ? (
                        <button
                            type="button"
                            onClick={handleResend}
                            className="resend-link"
                            style={{ marginTop: '1rem' }}
                        >
                            Resend verification email
                        </button>
                    ) : (
                        <div className="auth-alert success" style={{ marginTop: '1rem' }}>
                            Verification email resent!
                        </div>
                    )}
                    <p className="auth-footer">
                        <Link to="/login">Go to Login</Link>
                    </p>
                </div>
            </div>
        );
    }

    if (step === 'details') {
        return (
            <div className="auth-page">
                <div className="auth-card">
                    <h1>Create Your Account</h1>
                    <p className="text-secondary" style={{ textAlign: 'center', marginBottom: '1rem', fontSize: '0.9rem' }}>
                        {email}
                    </p>

                    {error && <div className="auth-alert error">{error}</div>}

                    <form onSubmit={handleDetailsSubmit} className="auth-form">
                        <div className="form-group">
                            <label htmlFor="reg-first-name">First Name</label>
                            <input
                                id="reg-first-name"
                                type="text"
                                value={firstName}
                                onChange={e => setFirstName(e.target.value)}
                                required
                                autoFocus
                            />
                        </div>
                        <div className="form-group">
                            <label htmlFor="reg-last-name">Last Name</label>
                            <input
                                id="reg-last-name"
                                type="text"
                                value={lastName}
                                onChange={e => setLastName(e.target.value)}
                                required
                            />
                        </div>
                        <div className="form-group">
                            <label htmlFor="reg-password">Password</label>
                            <input
                                id="reg-password"
                                type="password"
                                value={password}
                                onChange={e => setPassword(e.target.value)}
                                required
                                minLength={8}
                            />
                            {password.length > 0 && (
                                <div className="password-strength" style={{ color: strength.color }}>
                                    {strength.label}
                                    <span className="password-hint">
                                        (min 8 chars, 1 uppercase, 1 number)
                                    </span>
                                </div>
                            )}
                        </div>
                        <div className="form-group">
                            <label htmlFor="reg-confirm-password">Confirm Password</label>
                            <input
                                id="reg-confirm-password"
                                type="password"
                                value={confirmPassword}
                                onChange={e => setConfirmPassword(e.target.value)}
                                required
                            />
                            {confirmPassword.length > 0 && confirmPassword !== password && (
                                <div className="password-strength" style={{ color: '#cc0000' }}>
                                    Passwords do not match
                                </div>
                            )}
                        </div>
                        <button type="submit" disabled={isSubmitting}>
                            {isSubmitting ? 'Creating account...' : 'Register'}
                        </button>
                    </form>

                    <p className="auth-footer">
                        <button type="button" onClick={() => { setStep('email'); setError(null); }} className="resend-link">
                            Use a different email
                        </button>
                    </p>
                </div>
            </div>
        );
    }

    // Step: email
    return (
        <div className="auth-page">
            <div className="auth-card">
                <h1>Register</h1>

                {oauthError && (
                    <div className="auth-alert error">
                        {oauthError}
                        {oauthError.includes('already') && (
                            <span style={{ display: 'block', marginTop: '0.25rem', fontSize: '0.85rem' }}>
                                <Link to="/login" style={{ color: 'inherit', textDecoration: 'underline' }}>Go to login</Link>
                            </span>
                        )}
                    </div>
                )}
                {error && (
                    <div className="auth-alert error">
                        {error}
                        {error.includes('already exists') && (
                            <span style={{ display: 'block', marginTop: '0.25rem', fontSize: '0.85rem' }}>
                                <Link to="/login" style={{ color: 'inherit', textDecoration: 'underline' }}>Go to login</Link>
                            </span>
                        )}
                    </div>
                )}

                <form onSubmit={handleEmailSubmit} className="auth-form">
                    <div className="form-group">
                        <label htmlFor="reg-email">Email</label>
                        <input
                            id="reg-email"
                            type="email"
                            value={email}
                            onChange={e => setEmail(e.target.value)}
                            required
                            autoFocus
                        />
                    </div>
                    <button type="submit">Continue</button>
                </form>

                <div className="auth-divider">
                    <span>or</span>
                </div>

                <a href={GOOGLE_REGISTER_URL} className="google-btn">
                    <svg viewBox="0 0 24 24" width="20" height="20">
                        <path d="M22.56 12.25c0-.78-.07-1.53-.2-2.25H12v4.26h5.92a5.06 5.06 0 0 1-2.2 3.32v2.77h3.57c2.08-1.92 3.28-4.74 3.28-8.1z" fill="#4285F4"/>
                        <path d="M12 23c2.97 0 5.46-.98 7.28-2.66l-3.57-2.77c-.98.66-2.23 1.06-3.71 1.06-2.86 0-5.29-1.93-6.16-4.53H2.18v2.84C3.99 20.53 7.7 23 12 23z" fill="#34A853"/>
                        <path d="M5.84 14.09c-.22-.66-.35-1.36-.35-2.09s.13-1.43.35-2.09V7.07H2.18C1.43 8.55 1 10.22 1 12s.43 3.45 1.18 4.93l2.85-2.22.81-.62z" fill="#FBBC05"/>
                        <path d="M12 5.38c1.62 0 3.06.56 4.21 1.64l3.15-3.15C17.45 2.09 14.97 1 12 1 7.7 1 3.99 3.47 2.18 7.07l3.66 2.84c.87-2.6 3.3-4.53 6.16-4.53z" fill="#EA4335"/>
                    </svg>
                    Sign up with Google
                </a>

                <p className="auth-footer">
                    Already have an account? <Link to="/login">Log in here</Link>
                </p>
            </div>
        </div>
    );
}
