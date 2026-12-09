import { Head, Link, usePage } from '@inertiajs/react';

import Badge from '@/components/ui/Badge';
import Card from '@/components/ui/Card';

export default function Dashboard() {
    const { auth } = usePage().props;

    return (
        <>
            <Head title="Dashboard" />

            <div className="flex flex-col gap-6">
                <div>
                    <h1 className="text-2xl font-semibold">Dashboard</h1>
                    {auth.user && <p className="mt-1 text-muted">Signed in as {auth.user.name}.</p>}
                </div>

                <Card className="max-w-xl">
                    <div className="flex items-center justify-between gap-4">
                        <h2 className="text-base font-semibold">Next steps</h2>
                        <Badge tone="info">Coming soon</Badge>
                    </div>
                    <ul className="mt-3 list-disc space-y-1 pl-5 text-sm text-muted">
                        <li>
                            Link your bank accounts with Plaid on{' '}
                            <Link href="/accounts" className="text-secondary hover:underline">
                                Accounts
                            </Link>
                            .
                        </li>
                        <li>
                            Review your imported{' '}
                            <Link href="/transactions" className="text-secondary hover:underline">
                                Transactions
                            </Link>
                            .
                        </li>
                        <li>Set monthly spend goals per category.</li>
                    </ul>
                </Card>
            </div>
        </>
    );
}
