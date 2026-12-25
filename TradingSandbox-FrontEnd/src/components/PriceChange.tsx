const format = (n: number) =>
    Math.abs(n).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });

/** A gain or loss in dollars and percent, such as "+$1.02 (+0.72%) Today". */
export default function PriceChange({ from, to, label }: { from: number; to: number; label: string }) {
    const change = to - from;
    const sign = change >= 0 ? '+' : '-';
    const percent = from !== 0 ? (change / from) * 100 : 0;
    return (
        <div className={`portfolio-gain ${change >= 0 ? 'positive' : 'negative'}`}>
            {sign}${format(change)} ({sign}{format(percent)}%){' '}
            <span className="text-secondary">{label}</span>
        </div>
    );
}
