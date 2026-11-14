import type { ComponentPropsWithRef } from 'react';
import classes from './Tag.module.css';

export function Tag({ className, ...props }: ComponentPropsWithRef<'span'>) {
    return <span {...props} className={className ? `${classes.tag} ${className}` : classes.tag} />;
}
