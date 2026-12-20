import type { ComponentPropsWithRef } from 'react';
import classes from './StatusBadge.module.css';

export type StatusTone = 'neutral' | 'ok' | 'warn' | 'info' | 'error';

export interface StatusBadgeProps extends ComponentPropsWithRef<'span'> {
    tone: StatusTone;
}

export function StatusBadge({ tone, className, ...props }: StatusBadgeProps) {
    return <span {...props} className={className ? `${classes.badge} ${className}` : classes.badge} data-tone={tone} />;
}
