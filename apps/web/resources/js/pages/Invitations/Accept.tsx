import { Form, Head, usePage } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import FieldError from '@/components/ui/FieldError';
import Input from '@/components/ui/Input';
import Label from '@/components/ui/Label';

export default function Accept({ email }: { email: string }) {
    // The form posts back to the link it was opened from.
    const { url } = usePage();

    return (
        <>
            <Head title="Accept invitation" />

            <Card className="w-full max-w-sm">
                <h1 className="text-xl font-semibold">Accept your invitation</h1>
                <p className="mt-1 mb-6 text-sm text-muted">Choose a name and password for your account.</p>

                <Form
                    action={url}
                    method="post"
                    resetOnError={['password', 'password_confirmation']}
                    className="flex flex-col gap-4"
                >
                    {({ errors, processing }) => (
                        <>
                            <div>
                                <Label htmlFor="email">Email</Label>
                                <Input
                                    id="email"
                                    type="email"
                                    value={email}
                                    readOnly
                                    autoComplete="username"
                                    className="mt-1 text-muted"
                                />
                            </div>

                            <div>
                                <Label htmlFor="name">Name</Label>
                                <Input
                                    id="name"
                                    name="name"
                                    autoComplete="name"
                                    required
                                    autoFocus
                                    className="mt-1"
                                    aria-invalid={errors.name ? true : undefined}
                                    aria-describedby={errors.name ? 'name-error' : undefined}
                                />
                                <FieldError id="name-error" message={errors.name} />
                            </div>

                            <div>
                                <Label htmlFor="password">Password</Label>
                                <Input
                                    id="password"
                                    name="password"
                                    type="password"
                                    autoComplete="new-password"
                                    minLength={12}
                                    required
                                    className="mt-1"
                                    aria-invalid={errors.password ? true : undefined}
                                    aria-describedby={
                                        errors.password ? 'password-hint password-error' : 'password-hint'
                                    }
                                />
                                <p id="password-hint" className="mt-1 text-xs text-muted">
                                    At least 12 characters.
                                </p>
                                <FieldError id="password-error" message={errors.password} />
                            </div>

                            <div>
                                <Label htmlFor="password_confirmation">Confirm password</Label>
                                <Input
                                    id="password_confirmation"
                                    name="password_confirmation"
                                    type="password"
                                    autoComplete="new-password"
                                    required
                                    className="mt-1"
                                />
                            </div>

                            <Button type="submit" disabled={processing} className="w-full">
                                {processing ? 'Creating account…' : 'Create account'}
                            </Button>
                        </>
                    )}
                </Form>
            </Card>
        </>
    );
}
