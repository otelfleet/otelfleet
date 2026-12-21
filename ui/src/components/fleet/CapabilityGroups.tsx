import { Group, Stack, Text } from '@mantine/core';
import { Tag } from '../Tag';
import { capabilityGroups } from './fleetModel';

export interface CapabilityGroupsProps {
    capabilities: string[];
}

export function CapabilityGroups({ capabilities }: CapabilityGroupsProps) {
    const groups = capabilityGroups(capabilities);

    if (groups.length === 0) {
        return (
            <Text span fz={13} c="dimmed">
                No capabilities reported
            </Text>
        );
    }

    return (
        <Stack gap={12}>
            {groups.map(({ group, labels }) => (
                <Stack key={group} component="section" gap={4} aria-label={group}>
                    <Text component="h4" size="xs" fw={500} c="dimmed" m={0}>
                        {group}
                    </Text>
                    <Group gap={4}>
                        {labels.map((label) => <Tag key={label}>{label}</Tag>)}
                    </Group>
                </Stack>
            ))}
        </Stack>
    );
}
