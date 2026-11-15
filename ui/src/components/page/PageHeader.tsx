import type { ReactNode } from 'react';
import { Group, Title } from '@mantine/core';
import classes from './PageHeader.module.css';

export interface PageHeaderProps {
    title: ReactNode;
    actions?: ReactNode;
}

export function PageHeader({ title, actions }: PageHeaderProps) {
    return (
        <header className={classes.header}>
            <Title order={1} className={classes.title}>{title}</Title>
            {actions && <Group gap="sm">{actions}</Group>}
        </header>
    );
}
