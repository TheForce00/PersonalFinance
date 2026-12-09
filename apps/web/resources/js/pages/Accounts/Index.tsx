import { Head, router } from '@inertiajs/react';
import type { PlaidLinkOnSuccessMetadata } from 'react-plaid-link';

import PlaidLinkButton from '@/components/PlaidLinkButton';
import Badge, { type BadgeTone } from '@/components/ui/Badge';
import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import { money } from '@/lib/format';
import { showToast } from '@/lib/toast';

type ItemStatus = 'active' | 'login_required' | 'error' | 'removed';

interface Account {
    id: string;
    name: string;
    official_name: string;
    mask: string;
    type: string;
    subtype: string;
    /** Decimal strings with two places, or null when the bank doesn't say. */
    current_balance: string | null;
    available_balance: string | null;
    iso_currency_code: string;
    hidden: boolean;
}

interface Item {
    id: string;
    institution_id: string;
    institution_name: string;
    environment: string;
    status: ItemStatus;
    update_status: string;
    /** Plaid error code of the last failure, such as ITEM_LOGIN_REQUIRED; null when none. */
    last_error: string | null;
    /** Advisory Plaid webhook code, such as PENDING_EXPIRATION; null when none. */
    warning: string | null;
    last_synced_at: string | null;
    accounts: Account[];
}

interface Institution {
    id: string;
    name: string;
}

interface Props {
    items: Item[];
    /** Banks with a live connection in the current Plaid environment. */
    linked_institutions: Institution[];
    /** "sandbox" or "production"; "" when PLAID_ENV is invalid. */
    plaid_env: string;
    slots: { used: number; limit: number };
}

const statuses: Record<ItemStatus, { label: string; tone: BadgeTone }> = {
    active: { label: 'Active', tone: 'success' },
    login_required: { label: 'Sign-in needed', tone: 'danger' },
    error: { label: 'Error', tone: 'danger' },
    removed: { label: 'Removed', tone: 'neutral' },
};

const updateStatuses: Record<string, string> = {
    '': 'Waiting for the first import',
    TRANSACTIONS_UPDATE_STATUS_UNKNOWN: 'Import status unknown',
    NOT_READY: 'Preparing transactions',
    INITIAL_UPDATE_COMPLETE: 'Recent transactions imported; older history still loading',
    HISTORICAL_UPDATE_COMPLETE: 'Full history imported',
};

interface Warning {
    label: string;
    text: string;
    /** Shown only where the Reconnect button is. */
    action?: string;
}

const renewSoon: Warning = {
    label: 'Renew soon',
    text: 'This connection will need to be renewed soon.',
    action: 'Use Reconnect to keep it syncing.',
};

const warnings: Record<string, Warning> = {
    PENDING_EXPIRATION: renewSoon,
    PENDING_DISCONNECT: renewSoon,
    USER_ACCOUNT_REVOKED: { label: 'Account revoked', text: "One account's access was revoked at the bank." },
};

/** The Plaid error codes the app records, in words. */
const errorTexts: Record<string, string> = {
    ITEM_LOGIN_REQUIRED: 'The bank needs you to sign in again.',
    INSTITUTION_DOWN: "The bank's systems are down right now.",
    INSTITUTION_NOT_RESPONDING: "The bank isn't responding right now.",
    INSTITUTION_NO_LONGER_SUPPORTED: 'Plaid no longer supports this bank.',
    INVALID_ACCESS_TOKEN: 'Plaid no longer accepts this connection.',
    ITEM_NOT_FOUND: "Plaid can't find this connection.",
    ITEM_LOCKED: 'The bank locked this login after too many attempts.',
    USER_PERMISSION_REVOKED: 'Access to this bank was revoked.',
    ACCESS_NOT_GRANTED: "The bank didn't share the accounts.",
    NO_ACCOUNTS: 'Plaid found no accounts at this bank.',
};

function errorText(item: Item) {
    const code = item.last_error;
    if (!code) {
        return item.status === 'login_required'
            ? errorTexts.ITEM_LOGIN_REQUIRED
            : 'Plaid reported a problem with this connection.';
    }
    if (code.startsWith('HTTP ')) {
        return `Plaid couldn't be reached (${code}).`;
    }

    return errorTexts[code] ?? `Plaid reported ${code}.`;
}

const envNames: Record<string, string> = { sandbox: 'Sandbox', production: 'Production' };

/** Posts like router.post, and settles once the visit is over. */
function postAndWait(url: string, data: Record<string, string> = {}) {
    return new Promise<void>((resolve) => {
        router.post(url, data, { preserveScroll: true, onFinish: () => resolve() });
    });
}

function lastSynced(value: string | null) {
    if (!value) {
        return 'Never';
    }

    const minutes = Math.round((new Date(value).getTime() - Date.now()) / 60000);
    const format = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' });
    if (Math.abs(minutes) < 60) {
        return format.format(minutes, 'minute');
    }
    if (Math.abs(minutes) < 60 * 24) {
        return format.format(Math.round(minutes / 60), 'hour');
    }

    return format.format(Math.round(minutes / (60 * 24)), 'day');
}

function EnvBadge({ env }: { env: string }) {
    if (!envNames[env]) {
        return <Badge tone="danger">Plaid not configured</Badge>;
    }

    return <Badge tone={env === 'production' ? 'success' : 'info'}>{envNames[env]}</Badge>;
}

export default function AccountsIndex({ items, linked_institutions, plaid_env, slots }: Props) {
    const production = plaid_env === 'production';
    const slotsLeft = slots.used < slots.limit;

    // Lists the banks already linked before Link can create a (paid) duplicate.
    const confirmSlot = () => {
        if (!production) {
            return true;
        }
        let message = `This permanently uses 1 of your ${slots.limit} Plaid Trial connections (${slots.used} used).`;
        if (linked_institutions.length > 0) {
            message += ` Already linked: ${linked_institutions.map((linked) => linked.name).join(', ')}.`;
        }

        return confirm(`${message} Continue?`);
    };

    const saveLink = (publicToken: string, metadata: PlaidLinkOnSuccessMetadata) => {
        const institution = metadata.institution;
        if (institution && linked_institutions.some((linked) => linked.id === institution.institution_id)) {
            const again = confirm(
                `${institution.name} is already linked. Saving this adds a second connection to the same bank. Continue?`,
            );
            if (!again) {
                showToast('error', `Not linked: ${institution.name} is already connected.`);

                return;
            }
        }

        return postAndWait('/plaid/items', {
            public_token: publicToken,
            institution_id: institution?.institution_id ?? '',
            institution_name: institution?.name ?? '',
        });
    };

    const linkButton = (
        <PlaidLinkButton
            tokenUrl="/plaid/link-token"
            beforeOpen={confirmSlot}
            onSuccess={saveLink}
            disabled={production && !slotsLeft}
        >
            Link account
        </PlaidLinkButton>
    );

    return (
        <>
            <Head title="Accounts" />

            <div className="flex flex-col gap-6">
                <div className="flex flex-wrap items-center gap-x-4 gap-y-3">
                    <h1 className="text-2xl font-semibold">Accounts</h1>
                    <EnvBadge env={plaid_env} />
                    {production && (
                        <span className={slotsLeft ? 'text-sm text-muted' : 'text-sm text-danger'}>
                            Trial slots: {slots.used}/{slots.limit}
                        </span>
                    )}
                    <div className="ml-auto">{linkButton}</div>
                </div>

                {items.length === 0 ? (
                    <Card className="flex flex-col items-start gap-3">
                        <h2 className="text-base font-semibold">No accounts linked yet</h2>
                        <p className="text-sm text-muted">
                            Link a bank with Plaid to import its accounts and up to 2 years of transactions.
                        </p>
                        {linkButton}
                    </Card>
                ) : (
                    items.map((item) => (
                        <ItemCard key={item.id} item={item} appEnv={plaid_env} production={production} slots={slots} />
                    ))
                )}
            </div>
        </>
    );
}

interface ItemCardProps {
    item: Item;
    appEnv: string;
    production: boolean;
    slots: Props['slots'];
}

function ItemCard({ item, appEnv, production, slots }: ItemCardProps) {
    const removed = item.status === 'removed';
    // Its access token only works against the environment it was linked in.
    const otherEnv = item.environment !== appEnv;
    const status = statuses[item.status] ?? { label: item.status, tone: 'neutral' };
    const active = item.status === 'active';
    const warning = item.warning ? (warnings[item.warning] ?? { label: 'Warning', text: item.warning }) : null;
    // Only items of the current environment have buttons; update mode can
    // fix a sign-in, an error, or a warning.
    const canReconnect = !removed && !otherEnv && (!active || warning !== null);
    const problem = !removed && (!active || item.last_error) ? errorText(item) : null;
    const path = `/plaid/items/${item.id}`;

    const sync = () => router.post(`${path}/sync`, {}, { preserveScroll: true });

    const remove = () => {
        let message = `Remove ${item.institution_name}? This stops syncing. Plaid does not give back the connection slot.`;
        if (production) {
            message += ` (Trial slots used stay at ${slots.used}/${slots.limit})`;
        }
        if (confirm(message)) {
            router.delete(path, { preserveScroll: true });
        }
    };

    return (
        <Card className={removed || otherEnv ? 'opacity-60' : ''}>
            <div className="flex flex-wrap items-start gap-x-4 gap-y-3">
                <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                        <h2 className="truncate text-lg font-semibold">{item.institution_name}</h2>
                        <Badge tone={status.tone}>{status.label}</Badge>
                        {warning && !removed && <Badge tone="info">{warning.label}</Badge>}
                        {otherEnv && <EnvBadge env={item.environment} />}
                    </div>
                    <p className="mt-1 text-sm text-muted">
                        Last synced {lastSynced(item.last_synced_at)}
                        {' · '}
                        {updateStatuses[item.update_status] ?? item.update_status}
                    </p>
                    {problem && (
                        <p className="mt-1 text-sm text-danger">
                            {active ? `Last sync failed: ${problem}` : problem}
                            {canReconnect && !active && ' Use Reconnect to fix it.'}
                        </p>
                    )}
                    {warning && !removed && (
                        <p className="mt-1 text-sm text-secondary">
                            {warning.text}
                            {canReconnect && warning.action && ` ${warning.action}`}
                        </p>
                    )}
                    {otherEnv && (
                        <p className="mt-1 text-sm text-muted">
                            Linked in {envNames[item.environment] ?? item.environment}. Switch PLAID_ENV to manage it.
                        </p>
                    )}
                </div>

                {!removed && !otherEnv && (
                    <div className="flex flex-wrap gap-2">
                        {canReconnect && (
                            <PlaidLinkButton
                                tokenUrl={`${path}/link-token`}
                                onSuccess={() => postAndWait(`${path}/reconnected`)}
                                className="px-3 py-1.5"
                            >
                                Reconnect
                            </PlaidLinkButton>
                        )}
                        {active && (
                            <Button variant="secondary" className="px-3 py-1.5" onClick={sync}>
                                Sync now
                            </Button>
                        )}
                        <Button variant="danger" className="px-3 py-1.5" onClick={remove}>
                            Remove
                        </Button>
                    </div>
                )}
            </div>

            {item.accounts.length > 0 && (
                <ul className="mt-4 divide-y divide-border border-t border-border">
                    {item.accounts.map((account) => (
                        <AccountRow key={account.id} account={account} readOnly={otherEnv} />
                    ))}
                </ul>
            )}
        </Card>
    );
}

function AccountRow({ account, readOnly }: { account: Account; readOnly: boolean }) {
    const toggleHidden = () =>
        router.patch(`/accounts/${account.id}/hidden`, { hidden: !account.hidden }, { preserveScroll: true });

    return (
        <li className="flex flex-wrap items-center gap-x-4 gap-y-2 py-3">
            <div className={['min-w-0 flex-1', account.hidden ? 'opacity-60' : ''].join(' ')}>
                <p className="truncate font-medium">
                    {account.name}
                    {account.mask && <span className="ml-2 text-sm text-muted">••{account.mask}</span>}
                </p>
                <p className="text-sm text-muted capitalize">
                    {account.type}
                    {account.subtype && ` · ${account.subtype}`}
                </p>
            </div>

            <dl className="grid grid-cols-2 gap-x-6 text-right text-sm">
                <dt className="text-muted">Current</dt>
                <dt className="text-muted">Available</dt>
                <dd className="font-medium tabular-nums">
                    {money(account.current_balance, account.iso_currency_code)}
                </dd>
                <dd className="font-medium tabular-nums">
                    {money(account.available_balance, account.iso_currency_code)}
                </dd>
            </dl>

            {!readOnly && (
                <label className="flex items-center gap-2 text-sm text-muted">
                    <input
                        type="checkbox"
                        checked={account.hidden}
                        onChange={toggleHidden}
                        className="h-4 w-4 accent-primary"
                    />
                    Hidden
                </label>
            )}
        </li>
    );
}
