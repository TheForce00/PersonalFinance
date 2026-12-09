import { Link, usePage } from '@inertiajs/react';
import type { ReactNode } from 'react';

import Toaster from '@/components/Toaster';
import { buttonClasses } from '@/components/ui/Button';

interface NavItem {
    label: string;
    href: string;
}

// Add a page to the nav with one line here.
const navItems: NavItem[] = [
    { label: 'Dashboard', href: '/' },
    { label: 'Accounts', href: '/accounts' },
    { label: 'Transactions', href: '/transactions' },
    { label: 'Members', href: '/members' },
];

function isActive(currentUrl: string, href: string) {
    const path = currentUrl.split('?')[0];

    return href === '/' ? path === '/' : path === href || path.startsWith(href + '/');
}

/** The signed-in app shell: top nav, current user, log out, and toasts. */
export default function AppLayout({ children }: { children: ReactNode }) {
    const { props, url } = usePage();
    const user = props.auth.user;

    return (
        <div className="min-h-screen">
            <header className="border-b border-border bg-surface">
                <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-6 gap-y-2 px-4 py-3">
                    <Link href="/" className="text-base font-semibold text-foreground">
                        PersonalFinance
                    </Link>

                    <nav
                        aria-label="Main"
                        className="order-last flex w-full gap-1 overflow-x-auto sm:order-none sm:w-auto"
                    >
                        {navItems.map((item) => {
                            const active = isActive(url, item.href);

                            return (
                                <Link
                                    key={item.href}
                                    href={item.href}
                                    aria-current={active ? 'page' : undefined}
                                    className={[
                                        'rounded-md px-3 py-1.5 text-sm font-medium whitespace-nowrap',
                                        active
                                            ? 'bg-primary/15 text-primary'
                                            : 'text-muted hover:bg-surface-raised hover:text-foreground',
                                    ].join(' ')}
                                >
                                    {item.label}
                                </Link>
                            );
                        })}
                    </nav>

                    <div className="ml-auto flex items-center gap-3">
                        {user && <span className="max-w-40 truncate text-sm text-muted">{user.name}</span>}
                        <Link
                            href="/logout"
                            method="post"
                            as="button"
                            className={buttonClasses('ghost', 'px-3 py-1.5')}
                        >
                            Log out
                        </Link>
                    </div>
                </div>
            </header>

            <main className="mx-auto max-w-6xl px-4 py-8">{children}</main>

            <Toaster />
        </div>
    );
}
