import React, { useState } from 'react';
import { Link, useSearchParams, useNavigate } from 'react-router-dom';
import { register, login, GOOGLE_REGISTER_URL } from '../services/auth';
import { getErrorMessage } from '../services/api';
import { useAuth } from '../contexts/AuthContext';
import GoogleIcon from '../components/GoogleIcon';
import RecoveryCodes from '../components/RecoveryCodes';
import { getPasswordProblem, getPasswordStrength } from '../utils/password';

type Step = 'email' | 'details' | 'codes';

export default function Register() {
    const [step, setStep] = useState<Step>('email');
    const [email, setEmail] = useState('');
    const [password, setPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    const [firstName, setFirstName] = useState('');
    const [lastName, setLastName] = useState('');
    const [recoveryCodes, setRecoveryCodes] = useState<string[]>([]);
    const [error, setError] = useState<string | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);
    const navigate = useNavigate();
    const { refreshAuth } = useAuth();
    const [searchParams] = useSearchParams();
    const oauthError = searchParams.get('error');

    const strength = getPasswordStrength(password);

    const finish = async () => {
        await refreshAuth();
        navigate('/dashboard', { replace: true });
    };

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

        const problem = getPasswordProblem(password, confirmPassword);
        if (problem) {
            setError(problem);
            return;
        }

        setIsSubmitting(true);
        try {
            const codes = await register(email, password, firstName, lastName);
            await login(email, password);
            if (codes.length === 0) {
                await finish();
                return;
            }
            setRecoveryCodes(codes);
            setStep('codes');
        } catch (err) {
            const msg = getErrorMessage(err);
            if (msg === 'Email already in use') {
                setError('An account with this email already exists. Try logging in instead.');
            } else {
                setError(msg);
            }
        } finally {
            setIsSubmitting(false);
        }
    };

    if (step === 'codes') {
        return (
            <div className="auth-page">
                <div className="auth-card">
                    <h1>Save Your Recovery Codes</h1>
                    <RecoveryCodes codes={recoveryCodes} onDone={finish} />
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
                {error && <div className="auth-alert error">{error}</div>}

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
                    <GoogleIcon />
                    Sign up with Google
                </a>

                <p className="auth-footer">
                    Already have an account? <Link to="/login">Log in here</Link>
                </p>
            </div>
        </div>
    );
}
