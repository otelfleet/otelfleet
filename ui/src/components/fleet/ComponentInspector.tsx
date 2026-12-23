import { Group, Stack, Text } from '@mantine/core';
import { StatusBadge } from '../StatusBadge';
import { toneColor } from './fleetModel';
import type { FleetComponent } from './fleetModel';

export interface ComponentInspectorProps {
    component: FleetComponent;
}

export function ComponentInspector({ component }: ComponentInspectorProps) {
    return (
        <Stack gap={4} fz={13}>
            <Group gap={8}>
                <Text span fz={13} fw={600}>
                    {component.name}
                </Text>
                <Text span size="xs" c="dimmed">
                    {[component.kind, component.pipeline].filter(Boolean).join(' · ')}
                </Text>
                <StatusBadge tone={component.tone}>{component.status}</StatusBadge>
            </Group>
            {component.lastError && (
                <Text fz={13} c={toneColor(component.tone)} style={{ wordBreak: 'break-word' }}>
                    {component.lastError}
                </Text>
            )}
            {component.statusTime && (
                <Text span size="xs" c="dimmed" style={{ fontVariantNumeric: 'tabular-nums' }}>
                    {component.statusTime.toISOString()}
                </Text>
            )}
        </Stack>
    );
}
