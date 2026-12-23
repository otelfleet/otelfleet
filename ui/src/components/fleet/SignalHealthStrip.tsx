import { Group, Text } from '@mantine/core';
import { ToneDot } from './ToneDot';
import { signalRollup } from './fleetModel';
import type { FleetCollector, Signal } from './fleetModel';

export interface SignalHealthStripProps {
    collector: FleetCollector;
}

const SIGNALS: { signal: Signal; label: string }[] = [
    { signal: 'traces', label: 'Traces' },
    { signal: 'metrics', label: 'Metrics' },
    { signal: 'logs', label: 'Logs' },
];

export function SignalHealthStrip({ collector }: SignalHealthStripProps) {
    const rollup = signalRollup(collector);

    return (
        <Group gap="4px 12px">
            {SIGNALS.map(({ signal, label }) => {
                const { healthy, total, tone } = rollup[signal];
                return (
                    <Group key={signal} gap={6} wrap="nowrap">
                        <ToneDot tone={tone} />
                        <Text
                            span
                            size="xs"
                            c="dimmed"
                            data-tone={tone}
                            style={{ whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }}
                        >
                            {label} {total ? `${healthy}/${total}` : '—'}
                        </Text>
                    </Group>
                );
            })}
        </Group>
    );
}
