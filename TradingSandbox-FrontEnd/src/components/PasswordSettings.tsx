import { useEffect, useState, type FormEvent } from 'react';
import { changePassword, fetchRecoveryCodeCount, regenerateRecoveryCodes } from '../services/auth';
import { getErrorMessage } from '../services/api';
import { useToast } from '../contexts/ToastContext';
import { getPasswordProblem } from '../utils/password';
import RecoveryCodes from './RecoveryCodes';

type Mode = 'password' | 'codes' | null;

/** Account page section for changing the password and managing recovery codes. */
export default function PasswordSettings() {
    const { showToast } = useToast();
    const [mode, setMode] = useState<Mode>(null);
    const [remaining, setRemaining] = useState<number | null>(null);
    const [current, setCurrent] = useState('');
    const [password, setPassword] = useState('');
    const [confirmation, setConfirmation] = useState('');
    const [newCodes, setNewCodes] = useState<string[] | null>(null);
    const [error, setError] = useState<string | null>(null);
    const [submitting, setSubmitting] = useState(false);

    useEffect(() => {
        fetchRecoveryCodeCount().then(setRemaining).catch(() => {});
    }, []);

    const open = (next: Mode) => {
        setMode(next);
        setCurrent('');
        setPassword('');
        setConfirmation('');
        setError(null);
    };

    const handleSubmit = async (e: FormEvent) => {
        e.preventDefault();
        const problem = mode === 'password' ? getPasswordProblem(password, confirmation) : null;
        setError(problem);
        if (problem) return;

        setSubmitting(true);
        try {
            if (mode === 'password') {
                await changePassword(current, password);
                showToast('Password changed. Other devices have been signed out.', 'success');
            } else {
                const codes = await regenerateRecoveryCodes(current);
                setNewCodes(codes);
                setRemaining(codes.length);
            }
            open(null);
        } catch (err) {
            setError(getErrorMessage(err));
        } finally {
            setSubmitting(false);
        }
    };

    if (newCodes) {
        return (
            <div className="panel account-panel">
                <h3>New Recovery Codes</h3>
                <RecoveryCodes codes={newCodes} onDone={() => setNewCodes(null)} />
            </div>
        );
    }

    return (
        <div className="panel account-panel">
            <div className="account-row">
                <span className="account-label">Password</span>
                <button className="btn" onClick={() => open('password')}>Change</button>
            </div>
            <div className="account-row">
                <span className="account-label">
                    Recovery codes{remaining !== null && ` (${remaining} left)`}
                </span>
                <button className="btn" onClick={() => open('codes')}>
                    {remaining === 0 ? 'Create' : 'Replace'}
                </button>
            </div>
            {remaining === 0 && mode === null && (
                <p className="auth-alert info">
                    Create recovery codes so you can get back in if you forget your password.
                </p>
            )}

            {mode && (
                <form onSubmit={handleSubmit}>
                    {mode === 'codes' && remaining !== 0 && (
                        <p className="text-secondary">Your existing codes will stop working.</p>
                    )}
                    {error && <p className="error">{error}</p>}
                    <div className="form-group">
                        <label className="account-label" htmlFor="current-password">Current Password</label>
                        <input id="current-password" type="password" autoComplete="current-password"
                            value={current} onChange={e => setCurrent(e.target.value)} required autoFocus />
                    </div>
                    {mode === 'password' && (
                        <>
                            <div className="form-group">
                                <label className="account-label" htmlFor="new-password">New Password</label>
                                <input id="new-password" type="password" autoComplete="new-password"
                                    value={password} onChange={e => setPassword(e.target.value)} required />
                            </div>
                            <div className="form-group">
                                <label className="account-label" htmlFor="confirm-password">Confirm New Password</label>
                                <input id="confirm-password" type="password" autoComplete="new-password"
                                    value={confirmation} onChange={e => setConfirmation(e.target.value)} required />
                            </div>
                        </>
                    )}
                    <div className="flex gap-2 justify-center" style={{ marginTop: '0.5rem' }}>
                        <button type="button" className="btn" onClick={() => open(null)}>Cancel</button>
                        <button type="submit" className="btn btn-primary" disabled={submitting}>
                            {mode === 'password' ? 'Change Password' : 'Create Codes'}
                        </button>
                    </div>
                </form>
            )}
        </div>
    );
}
