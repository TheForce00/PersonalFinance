import type { InputHTMLAttributes } from 'react';

export default function Input({ className = '', ...props }: InputHTMLAttributes<HTMLInputElement>) {
    return (
        <input
            className={[
                'block w-full rounded-md border border-border bg-background px-3 py-2 text-sm text-foreground',
                'placeholder:text-muted focus:border-primary focus:outline-2 focus:outline-primary/40',
                'aria-invalid:border-danger',
                className,
            ].join(' ')}
            {...props}
        />
    );
}
