import { useState } from 'react';

interface Props {
    codes: string[];
    onDone: () => void;
}

/** Shows newly issued recovery codes. This is the only time they can be seen. */
export default function RecoveryCodes({ codes, onDone }: Props) {
    const [saved, setSaved] = useState(false);
    const [copyLabel, setCopyLabel] = useState('Copy codes');

    const handleCopy = async () => {
        try {
            await navigator.clipboard.writeText(codes.join('\n'));
            setCopyLabel('Copied');
        } catch {
            setCopyLabel('Copy failed, please select them instead');
        }
    };

    return (
        <div>
            <p className="text-secondary recovery-codes-intro">
                If you forget your password, one of these codes lets you set a new one. Each code
                works once. Keep them somewhere safe: <strong>you won't see them again</strong>, and
                we can't email you a reset link.
            </p>
            <ul className="recovery-codes">
                {codes.map(code => <li key={code}>{code}</li>)}
            </ul>
            <button type="button" className="btn recovery-codes-copy" onClick={handleCopy}>{copyLabel}</button>
            <label className="recovery-codes-confirm">
                <input type="checkbox" checked={saved} onChange={e => setSaved(e.target.checked)} />
                I've saved these codes
            </label>
            <button type="button" className="btn btn-primary recovery-codes-copy" disabled={!saved} onClick={onDone}>
                Continue
            </button>
        </div>
    );
}
