import { Box, Stack, Text, UnstyledButton } from '@mantine/core';
import type { BoxProps } from '@mantine/core';
import { memo } from 'react';
import type { ComponentPropsWithRef, CSSProperties } from 'react';
import type { StatusTone } from '../StatusBadge';
import { ConfigSyncStatus } from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import { configSyncStatusDisplay } from '../agents/agentStatus';
import { CollectorCard } from './CollectorCard';
import { collectorTone, signalRollup, toneColor } from './fleetModel';
import type { FleetCollector, Signal } from './fleetModel';

export type HeatmapDensity = 'dot' | 'tile' | 'card';

export interface HeatmapCellProps extends Omit<ComponentPropsWithRef<'button'>, 'children'> {
    collector: FleetCollector;
    density: HeatmapDensity;
    selected?: boolean;
}

const SIGNALS: Signal[] = ['traces', 'metrics', 'logs'];

const CELL_SIZE: Record<Exclude<HeatmapDensity, 'card'>, number> = { dot: 10, tile: 56 };

function Tile({ collector }: { collector: FleetCollector }) {
    const rollup = signalRollup(collector);
    const sync = collector.sync.status;
    const syncTone = configSyncStatusDisplay[sync]?.tone ?? 'neutral';
    return (
        <>
            <Stack gap={2}>
                {SIGNALS.map((signal) => (
                    <Box
                        key={signal}
                        h={4}
                        bg={toneColor(rollup[signal].tone)}
                        opacity={rollup[signal].total === 0 ? 0.35 : undefined}
                        data-signal={signal}
                        data-tone={rollup[signal].tone}
                        data-missing={rollup[signal].total === 0 ? '' : undefined}
                    />
                ))}
            </Stack>
            {sync !== ConfigSyncStatus.IN_SYNC && (
                <Box
                    pos="absolute"
                    top={0}
                    right={0}
                    w={12}
                    h={12}
                    bg={toneColor(syncTone)}
                    style={{ clipPath: 'polygon(0 0, 100% 0, 100% 100%)' }}
                    data-sync={ConfigSyncStatus[sync]}
                    data-tone={syncTone}
                />
            )}
            <Text pos="absolute" left={3} right={3} bottom={2} fz={10} lh="14px" truncate>
                {collector.name}
            </Text>
        </>
    );
}

function cellStyle(density: HeatmapDensity, tone: StatusTone): BoxProps {
    if (density === 'card') return { w: '100%' };
    const size = CELL_SIZE[density];
    if (density === 'dot') return { w: size, h: size, bg: toneColor(tone) };
    return {
        w: size,
        h: size,
        pt: 5,
        px: 4,
        pb: 3,
        bg: 'var(--fleet-base)',
        bd: `1px solid ${tone === 'ok' ? 'var(--fleet-line)' : toneColor(tone)}`,
        style: { overflow: 'hidden' },
    };
}

function HeatmapCellImpl({ collector, density, selected, ...props }: HeatmapCellProps) {
    const tone = collectorTone(collector);
    const { style, ...box } = cellStyle(density, tone);
    return (
        <UnstyledButton
            aria-label={`${collector.name}, ${tone}`}
            aria-pressed={selected ?? false}
            {...props}
            pos="relative"
            display="block"
            {...box}
            style={{
                boxSizing: 'border-box',
                outline: selected ? '2px solid var(--fleet-text-strong)' : undefined,
                outlineOffset: 2,
                ...(style as CSSProperties),
            }}
            data-collector-id={collector.id}
            data-density={density}
            data-tone={tone}
            data-selected={selected ? '' : undefined}
        >
            {density === 'tile' && <Tile collector={collector} />}
            {density === 'card' && <CollectorCard collector={collector} />}
        </UnstyledButton>
    );
}

export const HeatmapCell = memo(HeatmapCellImpl);
