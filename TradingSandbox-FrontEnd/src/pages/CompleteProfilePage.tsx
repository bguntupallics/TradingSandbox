import { useState } from 'react';
import { useNavigate, Navigate } from 'react-router-dom';
import { useAuth } from '../contexts/AuthContext';
import { completeProfile } from '../services/auth';
import { getErrorMessage } from '../services/api';

export default function CompleteProfilePage() {
    const { user, refreshAuth } = useAuth();
    const navigate = useNavigate();
    const [username, setUsername] = useState(user?.username || '');
    const [error, setError] = useState<string | null>(null);
    const [isSubmitting, setIsSubmitting] = useState(false);

    if (!user) return null;

    // If profile is already complete, go to dashboard
    if (user.profileComplete) {
        return <Navigate to="/dashboard" replace />;
    }

    const handleSubmit = async (e: React.FormEvent) => {
        e.preventDefault();
        setError(null);

        const trimmed = username.trim();
        if (trimmed.length < 3) {
            setError('Username must be at least 3 characters');
            return;
        }
        if (trimmed.length > 30) {
            setError('Username must be 30 characters or fewer');
            return;
        }
        if (!/^[a-zA-Z0-9_.\-]+$/.test(trimmed)) {
            setError('Username can only contain letters, numbers, underscores, hyphens, and dots');
            return;
        }

        setIsSubmitting(true);
        try {
            await completeProfile(trimmed);
            await refreshAuth();
            navigate('/dashboard', { replace: true });
        } catch (err) {
            setError(getErrorMessage(err));
        } finally {
            setIsSubmitting(false);
        }
    };

    return (
        <div className="auth-page">
            <div className="auth-card">
                <h1>Complete Your Profile</h1>
                <p className="text-secondary" style={{ textAlign: 'center', marginBottom: '1rem', fontSize: '0.9rem' }}>
                    Choose a username to get started.
                </p>

                {error && <div className="auth-alert error">{error}</div>}

                <form onSubmit={handleSubmit} className="auth-form">
                    <div className="form-group">
                        <label htmlFor="cp-username">Username</label>
                        <input
                            id="cp-username"
                            type="text"
                            value={username}
                            onChange={e => setUsername(e.target.value)}
                            required
                            minLength={3}
                            maxLength={30}
                            autoFocus
                        />
                        <span className="text-secondary" style={{ fontSize: '0.75rem' }}>
                            Letters, numbers, underscores, hyphens, and dots only
                        </span>
                    </div>
                    <button type="submit" disabled={isSubmitting}>
                        {isSubmitting ? 'Saving...' : 'Continue'}
                    </button>
                </form>
            </div>
        </div>
    );
}
