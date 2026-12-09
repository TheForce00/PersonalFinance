import type { ReactNode } from 'react';

import Toaster from '@/components/Toaster';

/** Centered layout for pages shown to guests, such as the login page. */
export default function GuestLayout({ children }: { children: ReactNode }) {
    return (
        <div className="flex min-h-screen flex-col items-center justify-center gap-6 px-4 py-12">
            <p className="text-lg font-semibold text-foreground">PersonalFinance</p>
            {children}
            <Toaster />
        </div>
    );
}
