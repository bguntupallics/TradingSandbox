/** Returns what's wrong with a new password, or null if it's acceptable. */
export function getPasswordProblem(password: string, confirmation: string): string | null {
    if (password !== confirmation) return 'Passwords do not match';
    if (password.length < 8) return 'Password must be at least 8 characters';
    if (!/[A-Z]/.test(password)) return 'Password must contain at least one uppercase letter';
    if (!/[0-9]/.test(password)) return 'Password must contain at least one number';
    return null;
}

export function getPasswordStrength(pw: string): { label: string; color: string } {
    if (pw.length < 8) return { label: 'Too short', color: '#cc0000' };
    const hasUpper = /[A-Z]/.test(pw);
    const hasNumber = /[0-9]/.test(pw);
    if (!hasUpper || !hasNumber) return { label: 'Weak', color: '#cc6600' };
    if (pw.length >= 12) return { label: 'Strong', color: '#009900' };
    return { label: 'Good', color: '#339900' };
}
