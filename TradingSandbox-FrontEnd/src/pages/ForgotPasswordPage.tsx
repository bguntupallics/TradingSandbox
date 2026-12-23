import { useState } from 'react';
import { Link } from 'react-router-dom';
import { GOOGLE_LOGIN_URL, recoverAccount } from '../services/auth';
import { getErrorMessage } from '../services/api';
import { getPasswordProblem } from '../utils/password';
import GoogleIcon from '../components/GoogleIcon';

export default function ForgotPasswordPage() {
    const [email, setEmail] = useState('');
    const [code, setCode] = useState('');
    const [password, setPassword] = useState('');
    const [confirmPassword, setConfirmPassword] = useState('');
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [done, setDone] = useState(false);
    const [error, setError] = useState<string | null>(null);

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        const problem = getPasswordProblem(password, confirmPassword);
        setError(problem);
        if (problem) return;

        setIsSubmitting(true);
        try {
            await recoverAccount(email, code, password);
            setDone(true);
        } catch (err) {
            setError(getErrorMessage(err));
        } finally {
            setIsSubmitting(false);
        }
    };

    if (done) {
        return (
            <div className="auth-page">
                <div className="auth-card">
                    <h1>Password Changed</h1>
                    <div className="auth-alert success">
                        You can now log in with your new password. That recovery code no longer works.
                    </div>
                    <p className="auth-footer"><Link to="/login">Go to login</Link></p>
                </div>
            </div>
        );
    }

    return (
        <div className="auth-page">
            <div className="auth-card">
                <h1>Forgot Password</h1>
                <p className="text-secondary recovery-codes-intro">
                    If your account's email is a Google account, sign in with Google. This gets you
                    back in and replaces your password.
                </p>
                <a href={GOOGLE_LOGIN_URL} className="google-btn">
                    <GoogleIcon />
                    Sign in with Google
                </a>

                <div className="auth-divider"><span>or use a recovery code</span></div>

                {error && <div className="auth-alert error">{error}</div>}

                <form onSubmit={handleSubmit} className="auth-form">
                    <div className="form-group">
                        <label htmlFor="recover-email">Email</label>
                        <input id="recover-email" type="email" autoComplete="username" value={email}
                            onChange={e => setEmail(e.target.value)} required />
                    </div>
                    <div className="form-group">
                        <label htmlFor="recover-code">Recovery Code</label>
                        <input id="recover-code" type="text" autoComplete="off" placeholder="XXXX-XXXX-XXXX-XXXX"
                            value={code} onChange={e => setCode(e.target.value)} required />
                    </div>
                    <div className="form-group">
                        <label htmlFor="recover-password">New Password</label>
                        <input id="recover-password" type="password" autoComplete="new-password" value={password}
                            onChange={e => setPassword(e.target.value)} required />
                    </div>
                    <div className="form-group">
                        <label htmlFor="recover-confirm">Confirm New Password</label>
                        <input id="recover-confirm" type="password" autoComplete="new-password" value={confirmPassword}
                            onChange={e => setConfirmPassword(e.target.value)} required />
                    </div>
                    <button type="submit" disabled={isSubmitting}>
                        {isSubmitting ? 'Changing password...' : 'Change Password'}
                    </button>
                </form>

                <p className="auth-footer">
                    Remember your password? <Link to="/login">Log in</Link>
                </p>
            </div>
        </div>
    );
}
