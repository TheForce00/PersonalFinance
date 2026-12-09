import type { LabelHTMLAttributes } from 'react';

export default function Label({ className = '', ...props }: LabelHTMLAttributes<HTMLLabelElement>) {
    return <label className={['block text-sm font-medium text-foreground', className].join(' ')} {...props} />;
}
