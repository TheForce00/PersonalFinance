import '@inertiajs/core';

export interface User {
    id: string;
    name: string;
    email: string;
    email_verified_at: string | null;
    created_at: string;
    updated_at: string;
}

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        // Handlers flash these with inertia.Flash(r, "success" | "error", message).
        flashDataType: {
            success?: string;
            error?: string;
            // The one-time invite link, flashed by POST /invitations.
            invite_url?: string;
        };
        // From share() in bootstrap/app.go.
        sharedPageProps: {
            name: string;
            status: string | null;
            auth: { user: User | null };
        };
    }
}
