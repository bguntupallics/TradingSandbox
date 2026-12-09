import { useState, useEffect } from 'react';
import {
    Bell,
    TrendingUp,
    TrendingDown,
    ShieldCheck,
    AlertCircle,
    Info,
    CheckCheck,
} from 'lucide-react';
import {
    fetchNotifications,
    markNotificationRead,
    markAllNotificationsRead,
} from '../services/api';
import type { NotificationItem } from '../services/api';
import Skeleton from '../components/Skeleton';
import '../styles/global.css';

function getNotificationIcon(type: string) {
    switch (type.toLowerCase()) {
        case 'trade_executed':
        case 'trade':
            return <TrendingUp size={18} style={{ color: 'var(--accent-green)' }} />;
        case 'trade_failed':
        case 'order_cancelled':
            return <TrendingDown size={18} style={{ color: 'var(--accent-red)' }} />;
        case 'security':
        case 'account':
            return <ShieldCheck size={18} style={{ color: '#6495ed' }} />;
        case 'alert':
        case 'warning':
            return <AlertCircle size={18} style={{ color: '#ffc107' }} />;
        default:
            return <Info size={18} style={{ color: 'var(--text-secondary)' }} />;
    }
}

function formatRelativeTime(dateStr: string): string {
    const now = Date.now();
    const date = new Date(dateStr).getTime();
    const diffMs = now - date;
    const diffSeconds = Math.floor(diffMs / 1000);
    const diffMinutes = Math.floor(diffSeconds / 60);
    const diffHours = Math.floor(diffMinutes / 60);
    const diffDays = Math.floor(diffHours / 24);

    if (diffSeconds < 60) return 'just now';
    if (diffMinutes < 60) return `${diffMinutes} minute${diffMinutes === 1 ? '' : 's'} ago`;
    if (diffHours < 24) return `${diffHours} hour${diffHours === 1 ? '' : 's'} ago`;
    if (diffDays < 30) return `${diffDays} day${diffDays === 1 ? '' : 's'} ago`;

    return new Date(dateStr).toLocaleDateString('en-US', {
        month: 'short',
        day: 'numeric',
    });
}

export default function NotificationsPage() {
    const [notifications, setNotifications] = useState<NotificationItem[]>([]);
    const [loading, setLoading] = useState(true);
    const [loadingMore, setLoadingMore] = useState(false);
    const [error, setError] = useState<string | null>(null);
    const [page, setPage] = useState(0);
    const [hasMore, setHasMore] = useState(true);

    const loadNotifications = async (pageNum: number, append = false) => {
        try {
            const result = await fetchNotifications(pageNum, 20);
            if (append) {
                setNotifications((prev) => [...prev, ...result.content]);
            } else {
                setNotifications(result.content);
            }
            setHasMore(!result.last);
            setError(null);
        } catch (err) {
            setError((err as Error).message);
        }
    };

    useEffect(() => {
        setLoading(true);
        loadNotifications(0).finally(() => setLoading(false));
    }, []);

    const handleLoadMore = async () => {
        const nextPage = page + 1;
        setLoadingMore(true);
        await loadNotifications(nextPage, true);
        setPage(nextPage);
        setLoadingMore(false);
    };

    const handleMarkAllRead = async () => {
        try {
            await markAllNotificationsRead();
            setNotifications((prev) =>
                prev.map((n) => ({ ...n, read: true }))
            );
        } catch {
            // Silently fail
        }
    };

    const handleMarkRead = async (id: number) => {
        try {
            await markNotificationRead(id);
            setNotifications((prev) =>
                prev.map((n) => (n.id === id ? { ...n, read: true } : n))
            );
        } catch {
            // Silently fail
        }
    };

    const unreadCount = notifications.filter((n) => !n.read).length;

    if (loading) {
        return (
            <div className="container dashboard fade-in">
                <h1>Notifications</h1>
                <div style={{ display: 'flex', flexDirection: 'column', gap: '0.75rem', marginTop: '1rem' }}>
                    {Array.from({ length: 5 }).map((_, i) => (
                        <div key={i} className="panel" style={{ display: 'flex', gap: '0.75rem', alignItems: 'center' }}>
                            <Skeleton width="36px" height="36px" borderRadius="50%" />
                            <div style={{ flex: 1, display: 'flex', flexDirection: 'column', gap: '0.375rem' }}>
                                <Skeleton width="70%" height="0.875rem" />
                                <Skeleton width="90%" height="0.75rem" />
                            </div>
                        </div>
                    ))}
                </div>
            </div>
        );
    }

    return (
        <div className="container dashboard fade-in">
            <div
                style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    marginBottom: '1rem',
                }}
            >
                <h1 style={{ marginBottom: 0 }}>
                    Notifications
                    {unreadCount > 0 && (
                        <span
                            className="text-secondary"
                            style={{ fontSize: '0.9rem', fontWeight: 400, marginLeft: '0.5rem' }}
                        >
                            ({unreadCount} unread)
                        </span>
                    )}
                </h1>
                {unreadCount > 0 && (
                    <button
                        onClick={handleMarkAllRead}
                        style={{
                            display: 'flex',
                            alignItems: 'center',
                            gap: '0.375rem',
                            fontSize: '0.85rem',
                        }}
                    >
                        <CheckCheck size={16} />
                        Mark all read
                    </button>
                )}
            </div>

            {error && <p className="error">{error}</p>}

            {notifications.length === 0 && !error && (
                <div className="panel">
                    <p
                        className="text-secondary"
                        style={{
                            textAlign: 'center',
                            padding: '2rem 0',
                            display: 'flex',
                            flexDirection: 'column',
                            alignItems: 'center',
                            gap: '0.5rem',
                        }}
                    >
                        <Bell size={32} strokeWidth={1.5} />
                        No notifications yet
                    </p>
                </div>
            )}

            {notifications.length > 0 && (
                <div
                    style={{
                        display: 'flex',
                        flexDirection: 'column',
                        gap: '0.5rem',
                    }}
                >
                    {notifications.map((n) => (
                        <div
                            key={n.id}
                            className="panel"
                            onClick={() => {
                                if (!n.read) handleMarkRead(n.id);
                            }}
                            style={{
                                display: 'flex',
                                gap: '0.75rem',
                                alignItems: 'flex-start',
                                cursor: n.read ? 'default' : 'pointer',
                                transition: 'background-color var(--transition)',
                            }}
                        >
                            {/* Icon */}
                            <div
                                style={{
                                    width: '36px',
                                    height: '36px',
                                    borderRadius: '50%',
                                    backgroundColor: 'var(--input-bg)',
                                    display: 'flex',
                                    alignItems: 'center',
                                    justifyContent: 'center',
                                    flexShrink: 0,
                                }}
                            >
                                {getNotificationIcon(n.type)}
                            </div>

                            {/* Content */}
                            <div style={{ flex: 1, minWidth: 0 }}>
                                <div
                                    style={{
                                        display: 'flex',
                                        alignItems: 'center',
                                        gap: '0.5rem',
                                    }}
                                >
                                    <span
                                        style={{
                                            fontWeight: n.read ? 400 : 600,
                                            fontSize: '0.9rem',
                                        }}
                                    >
                                        {n.title}
                                    </span>
                                    {!n.read && (
                                        <span
                                            style={{
                                                width: '8px',
                                                height: '8px',
                                                borderRadius: '50%',
                                                backgroundColor: '#6495ed',
                                                flexShrink: 0,
                                            }}
                                        />
                                    )}
                                </div>
                                <p
                                    className="text-secondary"
                                    style={{
                                        fontSize: '0.825rem',
                                        margin: '0.125rem 0 0 0',
                                        lineHeight: '1.4',
                                    }}
                                >
                                    {n.message}
                                </p>
                                <span
                                    className="text-secondary"
                                    style={{
                                        fontSize: '0.75rem',
                                        marginTop: '0.25rem',
                                        display: 'inline-block',
                                    }}
                                >
                                    {formatRelativeTime(n.createdAt)}
                                </span>
                            </div>
                        </div>
                    ))}
                </div>
            )}

            {/* Load More */}
            {hasMore && notifications.length > 0 && (
                <div
                    style={{
                        display: 'flex',
                        justifyContent: 'center',
                        marginTop: '1rem',
                    }}
                >
                    <button
                        onClick={handleLoadMore}
                        disabled={loadingMore}
                        style={{ fontSize: '0.9rem' }}
                    >
                        {loadingMore ? 'Loading...' : 'Load More'}
                    </button>
                </div>
            )}
        </div>
    );
}
