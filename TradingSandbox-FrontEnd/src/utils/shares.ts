/** A share count without trailing zeros, such as "10", "2.5" or "0.292795". */
export const formatShares = (shares: number): string =>
    shares.toLocaleString('en-US', { maximumFractionDigits: 6 });

/** A share count with its unit, such as "1 share" or "2.5 shares". */
export const describeShares = (shares: number): string =>
    `${formatShares(shares)} share${shares === 1 ? '' : 's'}`;

export const formatDollars = (value: number): string =>
    '$' + value.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
