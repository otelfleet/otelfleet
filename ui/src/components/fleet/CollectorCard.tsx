import { Box, Group, Paper, Text } from '@mantine/core';
import { CollectorState } from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import { StatusBadge } from '../StatusBadge';
import type { StatusTone } from '../StatusBadge';
import { collectorStateTone, configSyncStatusDisplay } from '../agents/agentStatus';
import { ScentRow } from './ScentRow';
import { SignalHealthStrip } from './SignalHealthStrip';
import { collectorTone, componentRollup, toneColor } from './fleetModel';
import type { FleetCollector } from './fleetModel';

export interface CollectorCardProps {
    collector: FleetCollector;
    expanded?: boolean;
    bare?: boolean;
}

const TONE_LABELS: Record<StatusTone, string> = {
    ok: 'Healthy',
    warn: 'Degraded',
    error: 'Failed',
    info: 'Applying',
    neutral: 'Unknown',
};

function componentsScent(collector: FleetCollector): { summary: string; tone: StatusTone } {
    if (collector.components.length === 0) return { summary: 'Not reported', tone: 'neutral' };
    const { counts, exceptions } = componentRollup(collector);
    const parts = [`${counts.ok} healthy`];
    if (counts.error) parts.push(`${counts.error} failed`);
    return { summary: parts.join(' · '), tone: exceptions[0]?.tone ?? 'ok' };
}

export function CollectorCard({ collector, expanded = false, bare = false }: CollectorCardProps) {
    const tone = collectorTone(collector);
    const label = tone === 'error' && collector.connection === CollectorState.DISCONNECTED
        ? 'Disconnected'
        : TONE_LABELS[tone];
    const sync = configSyncStatusDisplay[collector.sync.status];
    const components = componentsScent(collector);
    const identity = [
        collector.platform?.os,
        collector.platform?.arch,
        collector.version && `v${collector.version}`,
    ].filter(Boolean).join(' · ');

    const body = (
        <>
            <Group gap={8} wrap="nowrap" miw={0}>
                <Text span fz={13} fw={600} miw={0} truncate>
                    {collector.name}
                </Text>
                <StatusBadge tone={tone} style={{ marginLeft: 'auto' }}>
                    {label}
                </StatusBadge>
            </Group>
            {identity && (
                <Text mt={2} size="xs" c="dimmed" style={{ fontVariantNumeric: 'tabular-nums' }}>
                    {identity}
                </Text>
            )}
            {collector.lastError && (
                <Text
                    mt={8}
                    size="xs"
                    c={toneColor('error')}
                    lineClamp={2}
                    title={collector.lastError}
                    style={{ wordBreak: 'break-word' }}
                >
                    {collector.lastError}
                </Text>
            )}
            <Box mt={8}>
                <ScentRow
                    label="Connection"
                    summary={CollectorState[collector.connection] ?? 'UNKNOWN'}
                    tone={collectorStateTone(collector.connection)}
                />
                <ScentRow
                    label="Config sync"
                    summary={[sync?.label, collector.sync.reason].filter(Boolean).join(' · ')}
                    tone={sync?.tone}
                />
                <ScentRow label="Components" summary={components.summary} tone={components.tone} />
            </Box>
            {expanded && (
                <Box mt={8}>
                    <SignalHealthStrip collector={collector} />
                </Box>
            )}
        </>
    );

    return bare ? (
        <Box miw={0} data-tone={tone}>
            {body}
        </Box>
    ) : (
        <Paper p={12} miw={0} data-tone={tone}>
            {body}
        </Paper>
    );
}
