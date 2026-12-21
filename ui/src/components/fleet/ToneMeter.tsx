import { Box, Group, Text, UnstyledButton } from '@mantine/core';
import type { ReactNode } from 'react';
import type { StatusTone } from '../StatusBadge';
import { toneColor } from './fleetModel';

export interface ToneMeterProps {
    counts: Partial<Record<StatusTone, number>>;
    activeTone?: StatusTone;
    onSegmentClick?: (tone: StatusTone) => void;
    rightSection?: ReactNode;
}

const TONES: StatusTone[] = ['error', 'warn', 'info', 'neutral', 'ok'];

const tabularNums = { fontVariantNumeric: 'tabular-nums' } as const;

export function ToneMeter({ counts, activeTone, onSegmentClick, rightSection }: ToneMeterProps) {
    const segments = TONES.flatMap((tone) => {
        const count = counts[tone] ?? 0;
        return count > 0 ? [{ tone, count }] : [];
    });
    const total = segments.reduce((sum, { count }) => sum + count, 0);
    const showCounts = segments.length > 1;
    const segmentProps = (tone: StatusTone, count: number) => ({
        miw: 36,
        opacity: activeTone !== undefined && activeTone !== tone ? 0.4 : undefined,
        style: { flex: `${count} 1 0` },
    });

    return (
        <Box
            w="100%"
            style={{ display: 'grid', gridTemplateColumns: 'minmax(0, 1fr) auto', alignItems: 'center', columnGap: 8 }}
        >
            <Group gap={4} wrap="nowrap" aria-hidden>
                {segments.map(({ tone, count }) => (
                    <Box key={tone} h={4} bg={toneColor(tone)} {...segmentProps(tone, count)} />
                ))}
            </Group>
            <Group gap={8} wrap="nowrap">
                <Text size="xs" fw={600} aria-label="Total" style={tabularNums}>
                    {total}
                </Text>
                {rightSection}
            </Group>
            {showCounts && (
                <Group gap={4} wrap="nowrap" role="group" aria-label="Tone counts">
                    {segments.map(({ tone, count }) => {
                        const pressed = activeTone === tone;
                        const label = (
                            <Text
                                span
                                size="xs"
                                fw={500}
                                lh="18px"
                                px={4}
                                bg={pressed ? 'var(--fleet-tint)' : undefined}
                                style={tabularNums}
                            >
                                {count}
                            </Text>
                        );
                        const props = { ...segmentProps(tone, count), 'data-tone': tone, title: `${tone}: ${count}` };
                        return onSegmentClick ? (
                            <UnstyledButton
                                key={tone}
                                {...props}
                                aria-pressed={pressed}
                                onClick={() => onSegmentClick(tone)}
                            >
                                {label}
                            </UnstyledButton>
                        ) : (
                            <Box key={tone} {...props}>
                                {label}
                            </Box>
                        );
                    })}
                </Group>
            )}
        </Box>
    );
}
