import { Head, Link } from '@inertiajs/react';

import Badge from '@/components/ui/Badge';
import { buttonClasses } from '@/components/ui/Button';
import Card from '@/components/ui/Card';

interface Transaction {
    id: string;
    /** YYYY-MM-DD */
    date: string;
    description: string;
    account_name: string;
    account_mask: string;
    category_name: string | null;
    /** Plaid's sign, two decimals: positive is money out, negative money in. */
    amount: string;
    pending: boolean;
    iso_currency_code: string;
}

/** The JSON of the server's pagination.Paginator. */
interface Page<T> {
    data: T[];
    current_page: number;
    last_page: number;
    total: number;
    prev_page_url: string | null;
    next_page_url: string | null;
}

interface Props {
    transactions: Page<Transaction>;
}

/** Money out shows as a plain amount, money in with a minus sign. */
function money(amount: string, currency: string) {
    const value = Number(amount);
    const formatted = new Intl.NumberFormat(undefined, { style: 'currency', currency: currency || 'USD' }).format(
        Math.abs(value),
    );

    return value < 0 ? `−${formatted}` : formatted;
}

function formatDate(value: string) {
    const [year, month, day] = value.split('-').map(Number);

    return new Date(year, month - 1, day).toLocaleDateString(undefined, { dateStyle: 'medium' });
}

function accountLabel(tx: Transaction) {
    return tx.account_mask ? `${tx.account_name} ••${tx.account_mask}` : tx.account_name;
}

function Amount({ tx }: { tx: Transaction }) {
    const inflow = Number(tx.amount) < 0;

    return (
        <span className={['tabular-nums', inflow ? 'text-primary' : 'text-foreground'].join(' ')}>
            {money(tx.amount, tx.iso_currency_code)}
        </span>
    );
}

function Category({ name }: { name: string | null }) {
    return name ? <span>{name}</span> : <span className="text-muted">Uncategorized</span>;
}

function Description({ tx }: { tx: Transaction }) {
    return (
        <span className="flex items-center gap-2">
            <span className="truncate">{tx.description}</span>
            {tx.pending && <Badge tone="info">Pending</Badge>}
        </span>
    );
}

function Pagination({ page }: { page: Page<Transaction> }) {
    if (page.last_page <= 1) {
        return null;
    }

    const pageLink = (url: string | null, label: string) =>
        url ? (
            <Link href={url} className={buttonClasses('secondary', 'px-3 py-1.5')}>
                {label}
            </Link>
        ) : (
            <span
                aria-disabled="true"
                className={buttonClasses('secondary', 'cursor-not-allowed px-3 py-1.5 opacity-60')}
            >
                {label}
            </span>
        );

    return (
        <nav aria-label="Pagination" className="flex items-center justify-between gap-4">
            {pageLink(page.prev_page_url, 'Previous')}
            <span className="text-sm text-muted">
                Page {page.current_page} of {page.last_page}
            </span>
            {pageLink(page.next_page_url, 'Next')}
        </nav>
    );
}

export default function TransactionsIndex({ transactions }: Props) {
    const rows = transactions.data;

    return (
        <>
            <Head title="Transactions" />

            <div className="flex flex-col gap-6">
                <div>
                    <h1 className="text-2xl font-semibold">Transactions</h1>
                    {transactions.total > 0 && (
                        <p className="mt-1 text-sm text-muted">
                            {transactions.total} transactions, newest first. Money in shows with a minus sign.
                        </p>
                    )}
                </div>

                {rows.length === 0 ? (
                    <Card className="flex flex-col items-start gap-3">
                        <p className="text-muted">No transactions yet. Link an account to start importing.</p>
                        <Link href="/accounts" className={buttonClasses('primary')}>
                            Go to Accounts
                        </Link>
                    </Card>
                ) : (
                    <div className="overflow-hidden rounded-lg border border-border bg-surface shadow-sm">
                        <table className="hidden w-full text-sm sm:table">
                            <thead className="border-b border-border text-left text-muted">
                                <tr>
                                    <th className="px-4 py-3 font-medium">Date</th>
                                    <th className="px-4 py-3 font-medium">Description</th>
                                    <th className="px-4 py-3 font-medium">Account</th>
                                    <th className="px-4 py-3 font-medium">Category</th>
                                    <th className="px-4 py-3 text-right font-medium">Amount</th>
                                </tr>
                            </thead>
                            <tbody className="divide-y divide-border">
                                {rows.map((tx) => (
                                    <tr key={tx.id}>
                                        <td className="px-4 py-3 whitespace-nowrap text-muted">
                                            {formatDate(tx.date)}
                                        </td>
                                        <td className="max-w-72 px-4 py-3">
                                            <Description tx={tx} />
                                        </td>
                                        <td className="px-4 py-3 whitespace-nowrap">{accountLabel(tx)}</td>
                                        <td className="px-4 py-3">
                                            <Category name={tx.category_name} />
                                        </td>
                                        <td className="px-4 py-3 text-right whitespace-nowrap">
                                            <Amount tx={tx} />
                                        </td>
                                    </tr>
                                ))}
                            </tbody>
                        </table>

                        <ul className="divide-y divide-border sm:hidden">
                            {rows.map((tx) => (
                                <li key={tx.id} className="flex flex-col gap-1 px-4 py-3 text-sm">
                                    <div className="flex items-start justify-between gap-3">
                                        <span className="min-w-0 font-medium">
                                            <Description tx={tx} />
                                        </span>
                                        <Amount tx={tx} />
                                    </div>
                                    <div className="flex flex-wrap gap-x-2 text-xs text-muted">
                                        <span>{formatDate(tx.date)}</span>
                                        <span aria-hidden="true">·</span>
                                        <span>{accountLabel(tx)}</span>
                                        <span aria-hidden="true">·</span>
                                        <Category name={tx.category_name} />
                                    </div>
                                </li>
                            ))}
                        </ul>
                    </div>
                )}

                <Pagination page={transactions} />
            </div>
        </>
    );
}
