import { Group, Text } from '@mantine/core';
import type { StatusTone } from '../StatusBadge';
import { ToneDot } from './ToneDot';

export interface ScentRowProps {
    label: string;
    summary: string;
    tone?: StatusTone;
}

export function ScentRow({ label, summary, tone }: ScentRowProps) {
    return (
        <Group gap={8} wrap="nowrap" py={2} miw={0} data-tone={tone}>
            <ToneDot tone={tone} />
            <Text span size="xs" c="dimmed" w={88} style={{ flexShrink: 0 }}>
                {label}
            </Text>
            <Text span fz={13} miw={0} truncate style={{ fontVariantNumeric: 'tabular-nums' }}>
                {summary}
            </Text>
        </Group>
    );
}
