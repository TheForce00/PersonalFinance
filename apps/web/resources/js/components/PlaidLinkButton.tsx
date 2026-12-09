import { useHttp } from '@inertiajs/react';
import { useEffect, useState, type ReactNode } from 'react';
import { usePlaidLink, type PlaidLinkOnSuccessMetadata } from 'react-plaid-link';

import Button, { type ButtonVariant } from '@/components/ui/Button';
import { showToast } from '@/lib/toast';

interface Props {
    /** POST endpoint that answers {"link_token": "..."}. */
    tokenUrl: string;
    /** Runs before the link token is requested; return false to stop. */
    beforeOpen?: () => boolean;
    /**
     * Saves what Link returned. Return a promise that settles once the save
     * request finishes, and the button stays busy until then, so a second
     * click can't save (and, in production, pay for) the same link twice.
     */
    onSuccess: (publicToken: string, metadata: PlaidLinkOnSuccessMetadata) => void | Promise<void>;
    variant?: ButtonVariant;
    className?: string;
    disabled?: boolean;
    children: ReactNode;
}

interface LinkTokenResponse {
    link_token: string;
}

/**
 * The page's CSP nonce (from the csp-nonce meta tag in app.html). Plaid's
 * script copies its own tag's nonce onto the <style> it adds for the Link
 * overlay, so the script tag must carry it.
 */
function cspNonce() {
    if (typeof document === 'undefined') {
        return undefined;
    }

    return document.querySelector<HTMLMetaElement>('meta[property="csp-nonce"]')?.nonce || undefined;
}

function messageOf(body: string) {
    try {
        const parsed: unknown = JSON.parse(body);
        if (parsed && typeof parsed === 'object' && 'message' in parsed && typeof parsed.message === 'string') {
            return parsed.message;
        }
    } catch {
        // Not JSON: fall through to the generic message.
    }

    return "Couldn't start Plaid Link. Try again in a minute.";
}

/**
 * Opens Plaid Link. The link token is fetched only when the button is
 * clicked, since a token expires and, for a new connection, the server
 * refuses one once the Trial slots are used up.
 */
export default function PlaidLinkButton({
    tokenUrl,
    beforeOpen,
    onSuccess,
    variant = 'primary',
    className,
    disabled,
    children,
}: Props) {
    const [token, setToken] = useState<string | null>(null);
    const [saving, setSaving] = useState(false);
    const request = useHttp<Record<string, never>, LinkTokenResponse>({});

    const { open, ready } = usePlaidLink({
        token,
        cspNonce: cspNonce(),
        onSuccess: (publicToken, metadata) => {
            setToken(null);
            if (!publicToken) {
                return;
            }
            const saved = onSuccess(publicToken, metadata);
            if (saved) {
                setSaving(true);
                void saved.finally(() => setSaving(false));
            }
        },
        onExit: (error) => {
            setToken(null);
            if (error) {
                showToast('error', error.display_message ?? 'Plaid Link closed before finishing. Try again.');
            }
        },
    });

    useEffect(() => {
        if (token && ready) {
            open();
        }
    }, [token, ready, open]);

    const start = () => {
        if (beforeOpen && !beforeOpen()) {
            return;
        }

        request
            .post(tokenUrl, {
                onSuccess: (response) => setToken(response.link_token),
                onError: (errors) => showToast('error', Object.values(errors)[0] ?? "Couldn't start Plaid Link."),
                onHttpException: (response) => {
                    showToast('error', messageOf(response.data));
                },
                onNetworkError: () => {
                    showToast('error', "Couldn't reach the app. Check your connection and try again.");
                },
            })
            .catch(() => {
                // Already reported by the callbacks above.
            });
    };

    const busy = request.processing || token !== null || saving;

    return (
        <Button variant={variant} className={className} onClick={start} disabled={disabled || busy} aria-busy={busy}>
            {saving ? 'Saving…' : busy ? 'Opening Plaid…' : children}
        </Button>
    );
}
