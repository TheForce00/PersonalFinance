import { Form, Head, Link, usePage } from '@inertiajs/react';

import Badge from '@/components/ui/Badge';
import Button, { buttonClasses } from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import FieldError from '@/components/ui/FieldError';
import Input from '@/components/ui/Input';
import Label from '@/components/ui/Label';
import { showToast } from '@/lib/toast';

interface Member {
    id: string;
    name: string;
    email: string;
    role: 'owner' | 'member';
}

interface PendingInvitation {
    id: string;
    email: string;
    expires_at: string;
}

interface Props {
    members: Member[];
    invitations: PendingInvitation[];
    can: { invite: boolean };
}

function formatDate(value: string) {
    return new Date(value).toLocaleDateString(undefined, { dateStyle: 'medium' });
}

function InviteLink({ url }: { url: string }) {
    const copy = () => {
        navigator.clipboard.writeText(url).then(
            () => showToast('success', 'Link copied'),
            () => showToast('error', "Couldn't copy the link. Select it and copy it yourself."),
        );
    };

    return (
        <Card className="border-primary/50 bg-primary/5">
            <h2 className="text-base font-semibold">Invite link</h2>
            <p className="mt-1 text-sm text-muted">
                Send this link to the person you invited. It's shown only once and works for 7 days.
            </p>
            <div className="mt-4 flex flex-col gap-2 sm:flex-row">
                <Input
                    readOnly
                    value={url}
                    aria-label="Invite link"
                    onFocus={(event) => event.currentTarget.select()}
                    className="font-mono"
                />
                <Button onClick={copy} className="shrink-0">
                    Copy
                </Button>
            </div>
        </Card>
    );
}

export default function MembersIndex({ members, invitations, can }: Props) {
    const inviteUrl = usePage().flash.invite_url;

    return (
        <>
            <Head title="Members" />

            <div className="flex max-w-3xl flex-col gap-6">
                <h1 className="text-2xl font-semibold">Members</h1>

                {typeof inviteUrl === 'string' && <InviteLink url={inviteUrl} />}

                <Card className="py-2">
                    <ul className="divide-y divide-border">
                        {members.map((member) => (
                            <li key={member.id} className="flex items-center justify-between gap-4 py-3">
                                <div className="min-w-0">
                                    <p className="truncate font-medium">{member.name}</p>
                                    <p className="truncate text-sm text-muted">{member.email}</p>
                                </div>
                                <Badge tone={member.role === 'owner' ? 'success' : 'info'}>
                                    {member.role === 'owner' ? 'Owner' : 'Member'}
                                </Badge>
                            </li>
                        ))}
                    </ul>
                </Card>

                {invitations.length > 0 && (
                    <section className="flex flex-col gap-3">
                        <h2 className="text-lg font-semibold">Pending invitations</h2>
                        <Card className="py-2">
                            <ul className="divide-y divide-border">
                                {invitations.map((invitation) => (
                                    <li key={invitation.id} className="flex items-center justify-between gap-4 py-3">
                                        <div className="min-w-0">
                                            <p className="truncate font-medium">{invitation.email}</p>
                                            <p className="text-sm text-muted">
                                                Expires {formatDate(invitation.expires_at)}
                                            </p>
                                        </div>
                                        {can.invite && (
                                            <Link
                                                href={`/invitations/${invitation.id}`}
                                                method="delete"
                                                as="button"
                                                preserveScroll
                                                onBefore={() =>
                                                    confirm(`Revoke the invitation for ${invitation.email}?`)
                                                }
                                                className={buttonClasses('danger', 'px-3 py-1.5')}
                                            >
                                                Revoke
                                            </Link>
                                        )}
                                    </li>
                                ))}
                            </ul>
                        </Card>
                    </section>
                )}

                {can.invite && (
                    <Card>
                        <h2 className="text-base font-semibold">Invite someone</h2>
                        <p className="mt-1 text-sm text-muted">
                            They'll join your group as a member. You'll get a link to send them.
                        </p>

                        <Form
                            action="/invitations"
                            method="post"
                            resetOnSuccess
                            options={{ preserveScroll: true }}
                            className="mt-4 flex flex-col gap-3 sm:flex-row sm:items-start"
                        >
                            {({ errors, processing }) => (
                                <>
                                    <div className="flex-1">
                                        <Label htmlFor="email" className="sr-only">
                                            Email
                                        </Label>
                                        <Input
                                            id="email"
                                            name="email"
                                            type="email"
                                            placeholder="name@example.com"
                                            autoComplete="off"
                                            required
                                            aria-invalid={errors.email ? true : undefined}
                                            aria-describedby={errors.email ? 'email-error' : undefined}
                                        />
                                        <FieldError id="email-error" message={errors.email} />
                                    </div>
                                    <Button type="submit" disabled={processing} className="shrink-0">
                                        {processing ? 'Creating…' : 'Create invite link'}
                                    </Button>
                                </>
                            )}
                        </Form>
                    </Card>
                )}
            </div>
        </>
    );
}
