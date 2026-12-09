import '../css/app.css';
import { createInertiaApp } from '@inertiajs/react';

import AppLayout from '@/layouts/AppLayout';
import GuestLayout from '@/layouts/GuestLayout';
import { showFlashAsToasts } from '@/lib/toast';

showFlashAsToasts();

void createInertiaApp({
    serverHead: true,
    // The server's per-request CSP nonce, for the styles Inertia injects.
    nonce: document.querySelector<HTMLMetaElement>('meta[property="csp-nonce"]')?.nonce,
    // Pages under Auth/ and Invitations/ (the invitee's accept pages) use the
    // guest layout, the error page none, and every other page the app shell,
    // so new pages get the nav and toasts for free.
    layout: (name) => {
        if (name === 'Error') {
            return null;
        }

        return name.startsWith('Auth/') || name.startsWith('Invitations/') ? GuestLayout : AppLayout;
    },
    progress: {
        color: '#22c55e',
    },
});
