import { Box, Group, Stack, Text, UnstyledButton } from '@mantine/core';
import { useHover } from '@mantine/hooks';
import { ChevronDownIcon, ChevronRightIcon } from '@radix-ui/react-icons';
import { useState } from 'react';
import { StatusBadge } from '../StatusBadge';
import type { StatusTone } from '../StatusBadge';
import { toneColor } from './fleetModel';
import type { FleetComponent } from './fleetModel';

export interface ComponentHealthListProps {
    components: FleetComponent[];
    selectedId?: string;
    onSelect?: (component: FleetComponent) => void;
}

const EXCEPTION_ORDER: StatusTone[] = ['error', 'warn', 'info', 'neutral'];

function ComponentRow({
    component,
    selected,
    onSelect,
}: {
    component: FleetComponent;
    selected: boolean;
    onSelect?: (component: FleetComponent) => void;
}) {
    const { hovered, ref } = useHover<HTMLButtonElement>();
    const props = {
        display: 'block',
        w: '100%',
        miw: 0,
        py: 6,
        px: 8,
        bg: selected || (onSelect && hovered) ? 'var(--fleet-tint)' : undefined,
        style: { borderBottom: '1px solid var(--fleet-line)' },
        'aria-current': selected || undefined,
    };
    const content = (
        <>
            <Group gap={8} wrap="nowrap" miw={0}>
                <Text span fz={13} fw={500}>
                    {component.name}
                </Text>
                <Text span size="xs" c="dimmed">
                    {[component.kind, component.pipeline].filter(Boolean).join(' · ')}
                </Text>
                <StatusBadge tone={component.tone} style={{ marginLeft: 'auto' }}>
                    {component.status}
                </StatusBadge>
            </Group>
            {component.lastError && (
                <Text mt={4} size="xs" c={toneColor(component.tone)} style={{ wordBreak: 'break-word' }}>
                    {component.lastError}
                </Text>
            )}
        </>
    );

    return onSelect ? (
        <UnstyledButton ref={ref} {...props} onClick={() => onSelect(component)}>
            {content}
        </UnstyledButton>
    ) : (
        <Box {...props}>{content}</Box>
    );
}

export function ComponentHealthList({ components, selectedId, onSelect }: ComponentHealthListProps) {
    const [expanded, setExpanded] = useState(false);
    const { hovered, ref } = useHover<HTMLButtonElement>();

    if (components.length === 0) {
        return (
            <Text span fz={13} c="dimmed">
                No component health reported
            </Text>
        );
    }

    const exceptions = components
        .filter((c) => c.tone !== 'ok')
        .sort((a, b) => EXCEPTION_ORDER.indexOf(a.tone) - EXCEPTION_ORDER.indexOf(b.tone));
    const healthy = components.filter((c) => c.tone === 'ok');
    const row = (c: FleetComponent) => (
        <ComponentRow key={c.id} component={c} selected={c.id === selectedId} onSelect={onSelect} />
    );

    return (
        <Stack gap={0}>
            {exceptions.map(row)}
            {healthy.length > 0 && (
                <UnstyledButton
                    ref={ref}
                    display="flex"
                    py={6}
                    px={8}
                    bg={hovered ? 'var(--fleet-tint)' : undefined}
                    style={{ alignItems: 'center', gap: 8, alignSelf: 'flex-start' }}
                    aria-expanded={expanded}
                    onClick={() => setExpanded(!expanded)}
                >
                    {expanded ? <ChevronDownIcon aria-hidden /> : <ChevronRightIcon aria-hidden />}
                    <StatusBadge tone="ok">{healthy.length} healthy</StatusBadge>
                </UnstyledButton>
            )}
            {expanded && healthy.map(row)}
        </Stack>
    );
}
