import { Head, Link } from '@inertiajs/react';

import Card from '@/components/ui/Card';

export default function Invalid() {
    return (
        <>
            <Head title="Invitation not valid" />

            <Card className="w-full max-w-sm">
                <p>This invitation link is invalid or has expired. Ask the person who invited you for a new link.</p>
                <Link href="/login" className="mt-4 inline-block text-sm font-medium text-secondary hover:underline">
                    Go to log in
                </Link>
            </Card>
        </>
    );
}
