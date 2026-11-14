import type { ReactNode } from 'react';
import { Group, Text, Title } from '@mantine/core';
import classes from './PageHeader.module.css';

export interface PageHeaderProps {
    title: ReactNode;
    subtitle?: ReactNode;
    actions?: ReactNode;
}

export function PageHeader({ title, subtitle, actions }: PageHeaderProps) {
    return (
        <header className={classes.header}>
            <div>
                <Title order={1} className={classes.title}>{title}</Title>
                {subtitle && <Text className={classes.subtitle}>{subtitle}</Text>}
            </div>
            {actions && <Group gap="sm">{actions}</Group>}
        </header>
    );
}
