import type { ButtonHTMLAttributes } from 'react';

export type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'ghost';

const variants: Record<ButtonVariant, string> = {
    primary: 'bg-primary text-primary-foreground hover:bg-primary-hover',
    secondary: 'bg-secondary text-secondary-foreground hover:bg-secondary-hover',
    danger: 'bg-danger text-danger-foreground hover:bg-danger-hover',
    ghost: 'text-muted hover:bg-surface-raised hover:text-foreground',
};

/** Classes for a button, also used to style an Inertia <Link> as a button. */
export function buttonClasses(variant: ButtonVariant = 'primary', className = '') {
    return [
        'inline-flex items-center justify-center gap-2 rounded-md px-4 py-2 text-sm font-medium transition-colors',
        'focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary',
        'disabled:cursor-not-allowed disabled:opacity-60',
        variants[variant],
        className,
    ].join(' ');
}

interface Props extends ButtonHTMLAttributes<HTMLButtonElement> {
    variant?: ButtonVariant;
}

export default function Button({ variant = 'primary', className, type = 'button', ...props }: Props) {
    return <button type={type} className={buttonClasses(variant, className)} {...props} />;
}
