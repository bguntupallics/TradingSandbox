import type { CSSProperties } from 'react';

const shimmerKeyframes = `
@keyframes skeleton-shimmer {
    0% { background-position: -200% 0; }
    100% { background-position: 200% 0; }
}
`;

// Inject the keyframes once
let stylesInjected = false;
function injectStyles() {
    if (stylesInjected) return;
    const style = document.createElement('style');
    style.textContent = shimmerKeyframes;
    document.head.appendChild(style);
    stylesInjected = true;
}

interface SkeletonProps {
    width?: string | number;
    height?: string | number;
    borderRadius?: string | number;
    style?: CSSProperties;
}

export default function Skeleton({
    width = '100%',
    height = '1rem',
    borderRadius = 'var(--radius-sm)',
    style,
}: SkeletonProps) {
    injectStyles();

    return (
        <div
            style={{
                width,
                height,
                borderRadius,
                background: 'linear-gradient(90deg, var(--bg-panel) 25%, var(--bg-panel-hover) 50%, var(--bg-panel) 75%)',
                backgroundSize: '200% 100%',
                animation: 'skeleton-shimmer 1.5s ease-in-out infinite',
                ...style,
            }}
        />
    );
}

/** A row of skeleton text lines */
export function SkeletonRow({ lines = 3 }: { lines?: number }) {
    return (
        <div style={{ display: 'flex', flexDirection: 'column', gap: '0.5rem' }}>
            {Array.from({ length: lines }).map((_, i) => (
                <Skeleton
                    key={i}
                    height="0.875rem"
                    width={i === lines - 1 ? '60%' : '100%'}
                />
            ))}
        </div>
    );
}

/** A block skeleton for cards/charts */
export function SkeletonBlock({
    height = '200px',
    borderRadius = 'var(--radius-lg)',
}: {
    height?: string | number;
    borderRadius?: string | number;
}) {
    return <Skeleton width="100%" height={height} borderRadius={borderRadius} />;
}
