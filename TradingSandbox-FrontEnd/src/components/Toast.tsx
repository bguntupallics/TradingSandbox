import { useEffect, useState } from 'react';

export interface ToastMessage {
    id: string;
    message: string;
    type: 'success' | 'error' | 'info';
}

interface ToastItemProps {
    toast: ToastMessage;
    onRemove: (id: string) => void;
}

function ToastItem({ toast, onRemove }: ToastItemProps) {
    const [visible, setVisible] = useState(false);

    useEffect(() => {
        // Trigger fade-in
        requestAnimationFrame(() => setVisible(true));

        const timer = setTimeout(() => {
            setVisible(false);
            setTimeout(() => onRemove(toast.id), 300);
        }, 3000);

        return () => clearTimeout(timer);
    }, [toast.id, onRemove]);

    const bgColor =
        toast.type === 'success'
            ? 'var(--accent-green-bg)'
            : toast.type === 'error'
              ? 'var(--accent-red-bg)'
              : 'rgba(100, 149, 237, 0.12)';

    const textColor =
        toast.type === 'success'
            ? 'var(--accent-green)'
            : toast.type === 'error'
              ? 'var(--accent-red)'
              : '#6495ed';

    const borderColor =
        toast.type === 'success'
            ? 'rgba(76, 175, 80, 0.25)'
            : toast.type === 'error'
              ? 'rgba(244, 67, 54, 0.25)'
              : 'rgba(100, 149, 237, 0.25)';

    return (
        <div
            style={{
                backgroundColor: bgColor,
                color: textColor,
                border: `1px solid ${borderColor}`,
                borderRadius: 'var(--radius-md)',
                padding: '0.75rem 1rem',
                fontSize: '0.9rem',
                fontWeight: 500,
                boxShadow: 'var(--shadow-md)',
                opacity: visible ? 1 : 0,
                transform: visible ? 'translateY(0)' : 'translateY(8px)',
                transition: 'opacity 0.3s ease, transform 0.3s ease',
                pointerEvents: 'auto',
                maxWidth: '360px',
                wordBreak: 'break-word',
            }}
        >
            {toast.message}
        </div>
    );
}

interface ToastContainerProps {
    toasts: ToastMessage[];
    onRemove: (id: string) => void;
}

export default function ToastContainer({ toasts, onRemove }: ToastContainerProps) {
    if (toasts.length === 0) return null;

    return (
        <div
            style={{
                position: 'fixed',
                bottom: '1.5rem',
                right: '1.5rem',
                display: 'flex',
                flexDirection: 'column-reverse',
                gap: '0.5rem',
                zIndex: 9999,
                pointerEvents: 'none',
            }}
        >
            {toasts.map((toast) => (
                <ToastItem key={toast.id} toast={toast} onRemove={onRemove} />
            ))}
        </div>
    );
}
