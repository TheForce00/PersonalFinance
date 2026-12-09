import { useSyncExternalStore } from 'react';

import { dismissToast, getToasts, subscribeToToasts } from '@/lib/toast';

const toneClasses = {
    success: 'border-primary/40 before:bg-primary',
    error: 'border-danger/40 before:bg-danger',
};

/** Shows the toasts raised from flash messages (see lib/toast.ts). */
export default function Toaster() {
    const toasts = useSyncExternalStore(subscribeToToasts, getToasts, getToasts);

    return (
        <div
            aria-live="polite"
            className="pointer-events-none fixed inset-x-4 bottom-4 z-50 flex flex-col items-end gap-2 sm:inset-x-auto sm:right-4"
        >
            {toasts.map((toast) => (
                <div
                    key={toast.id}
                    role={toast.tone === 'error' ? 'alert' : 'status'}
                    className={[
                        'pointer-events-auto relative flex w-full items-start gap-3 overflow-hidden rounded-md border bg-surface-raised py-3 pr-3 pl-4 text-sm shadow-lg sm:w-80',
                        'before:absolute before:inset-y-0 before:left-0 before:w-1',
                        toneClasses[toast.tone],
                    ].join(' ')}
                >
                    <p className="flex-1">{toast.message}</p>
                    <button
                        type="button"
                        onClick={() => dismissToast(toast.id)}
                        className="text-muted hover:text-foreground"
                        aria-label="Dismiss"
                    >
                        ×
                    </button>
                </div>
            ))}
        </div>
    );
}
