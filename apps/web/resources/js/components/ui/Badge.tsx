import type { HTMLAttributes } from 'react';

export type BadgeTone = 'success' | 'info' | 'danger' | 'neutral';

const tones: Record<BadgeTone, string> = {
    success: 'bg-primary/15 text-primary',
    info: 'bg-secondary/15 text-secondary',
    danger: 'bg-danger/15 text-danger',
    neutral: 'bg-surface-raised text-muted',
};

interface Props extends HTMLAttributes<HTMLSpanElement> {
    tone?: BadgeTone;
}

export default function Badge({ tone = 'neutral', className = '', ...props }: Props) {
    return (
        <span
            className={[
                'inline-flex items-center rounded-full px-2 py-0.5 text-xs font-medium',
                tones[tone],
                className,
            ].join(' ')}
            {...props}
        />
    );
}
