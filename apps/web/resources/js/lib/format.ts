/** Formats an amount of money, or "—" when the bank doesn't say. */
export function money(amount: string | number | null, currency: string) {
    if (amount === null) {
        return '—';
    }

    return new Intl.NumberFormat(undefined, { style: 'currency', currency: currency || 'USD' }).format(Number(amount));
}
