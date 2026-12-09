import { Form, Head } from '@inertiajs/react';

import Button from '@/components/ui/Button';
import Card from '@/components/ui/Card';
import FieldError from '@/components/ui/FieldError';
import Input from '@/components/ui/Input';
import Label from '@/components/ui/Label';

export default function Login() {
    return (
        <>
            <Head title="Log in" />

            <Card className="w-full max-w-sm">
                <h1 className="mb-6 text-xl font-semibold">Log in</h1>

                <Form action="/login" method="post" resetOnError={['password']} className="flex flex-col gap-4">
                    {({ errors, processing }) => (
                        <>
                            <div>
                                <Label htmlFor="email">Email</Label>
                                <Input
                                    id="email"
                                    name="email"
                                    type="email"
                                    autoComplete="username"
                                    required
                                    autoFocus
                                    className="mt-1"
                                    aria-invalid={errors.email ? true : undefined}
                                    aria-describedby={errors.email ? 'email-error' : undefined}
                                />
                                <FieldError id="email-error" message={errors.email} />
                            </div>

                            <div>
                                <Label htmlFor="password">Password</Label>
                                <Input
                                    id="password"
                                    name="password"
                                    type="password"
                                    autoComplete="current-password"
                                    required
                                    className="mt-1"
                                    aria-invalid={errors.password ? true : undefined}
                                    aria-describedby={errors.password ? 'password-error' : undefined}
                                />
                                <FieldError id="password-error" message={errors.password} />
                            </div>

                            <label className="flex items-center gap-2 text-sm text-muted">
                                <input type="checkbox" name="remember" value="1" className="size-4 accent-primary" />
                                Remember me
                            </label>

                            <Button type="submit" disabled={processing} className="w-full">
                                {processing ? 'Logging in…' : 'Log in'}
                            </Button>
                        </>
                    )}
                </Form>
            </Card>
        </>
    );
}
