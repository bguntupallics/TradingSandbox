import { Link } from 'react-router-dom';
import '../styles/global.css';

export default function NotFoundPage() {
    return (
        <div className="auth-page">
            <div
                className="auth-card"
                style={{ textAlign: 'center' }}
            >
                <h1
                    style={{
                        fontSize: '3.5rem',
                        fontWeight: 800,
                        marginBottom: '0.5rem',
                        color: 'var(--text-secondary)',
                    }}
                >
                    404
                </h1>
                <h2
                    style={{
                        fontWeight: 600,
                        marginBottom: '0.75rem',
                    }}
                >
                    Page Not Found
                </h2>
                <p
                    className="text-secondary"
                    style={{
                        fontSize: '0.9rem',
                        marginBottom: '1.5rem',
                        lineHeight: '1.5',
                    }}
                >
                    The page you are looking for does not exist or has been moved.
                </p>
                <Link
                    to="/dashboard"
                    className="btn btn-primary"
                    style={{
                        display: 'inline-block',
                        textDecoration: 'none',
                        padding: '0.75rem 1.5rem',
                    }}
                >
                    Back to Dashboard
                </Link>
            </div>
        </div>
    );
}
