import { router } from '@inertiajs/react';

export type ToastTone = 'success' | 'error';

export interface Toast {
    id: number;
    tone: ToastTone;
    message: string;
}

const durations: Record<ToastTone, number> = { success: 5000, error: 8000 };

let toasts: Toast[] = [];
let nextId = 1;
const listeners = new Set<() => void>();

function emit() {
    for (const listener of listeners) {
        listener();
    }
}

export function showToast(tone: ToastTone, message: string) {
    const id = nextId++;
    toasts = [...toasts, { id, tone, message }];
    emit();
    setTimeout(() => dismissToast(id), durations[tone]);
}

export function dismissToast(id: number) {
    toasts = toasts.filter((toast) => toast.id !== id);
    emit();
}

export function subscribeToToasts(listener: () => void) {
    listeners.add(listener);

    return () => {
        listeners.delete(listener);
    };
}

export function getToasts() {
    return toasts;
}

/**
 * Turns the `success` and `error` flash values that handlers set with
 * inertia.Flash into toasts. Call once, before createInertiaApp, so the
 * flash of the first page load is caught too.
 */
export function showFlashAsToasts() {
    return router.on('flash', (event) => {
        const { success, error } = event.detail.flash;

        if (typeof success === 'string') {
            showToast('success', success);
        }
        if (typeof error === 'string') {
            showToast('error', error);
        }
    });
}
