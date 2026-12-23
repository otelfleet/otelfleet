import { Group, Paper, Stack } from '@mantine/core';
import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect } from 'storybook/test';
import { CollectorState } from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import { StatusBadge } from '../StatusBadge';
import type { StatusTone } from '../StatusBadge';
import {
    DEGRADED_COLLECTOR,
    DISCONNECTED_COLLECTOR,
    FAILED_COLLECTOR,
    HEALTHY_COLLECTOR,
    NO_HEALTH_COLLECTOR,
    NO_OWN_TELEMETRY_COLLECTOR,
    mockCollector,
    mockCollectorView,
} from './fleetMocks';
import { capabilityGroups, collectorTone, signalRollup, toFleetCollector } from './fleetModel';
import type { FleetCollector } from './fleetModel';

const FIXTURES: { key: string; collector: FleetCollector; tone: StatusTone }[] = [
    { key: 'healthy', collector: HEALTHY_COLLECTOR, tone: 'ok' },
    { key: 'degraded', collector: DEGRADED_COLLECTOR, tone: 'warn' },
    { key: 'failed', collector: FAILED_COLLECTOR, tone: 'error' },
    { key: 'disconnected', collector: DISCONNECTED_COLLECTOR, tone: 'error' },
    { key: 'unknown', collector: mockCollector({ connection: CollectorState.UNKNOWN }), tone: 'neutral' },
    { key: 'no-health', collector: NO_HEALTH_COLLECTOR, tone: 'ok' },
    { key: 'no-own-telemetry', collector: NO_OWN_TELEMETRY_COLLECTOR, tone: 'ok' },
];

function Model() {
    return (
        <Stack gap={16}>
            {FIXTURES.map(({ key, collector }) => {
                const adapted = toFleetCollector(mockCollectorView(collector));
                const tone = collectorTone(adapted);
                const rollup = signalRollup(adapted);
                return (
                    <Paper key={key} component="section" data-fixture={key} p={12}>
                        <Group gap={8}>
                            <strong>{adapted.name}</strong>
                            <StatusBadge tone={tone}>{tone}</StatusBadge>
                        </Group>
                        <div>Components: {adapted.components.length}</div>
                        <div>
                            {Object.entries(rollup).map(([signal, r]) => `${signal} ${r.healthy}/${r.total}`).join(' · ')}
                        </div>
                        <div>
                            {capabilityGroups(adapted.capabilities).map((g) => `${g.group}: ${g.labels.join(', ')}`).join(' · ')}
                        </div>
                    </Paper>
                );
            })}
        </Stack>
    );
}

const meta = {
    title: 'Fleet/Model',
    render: () => <Model />,
} satisfies Meta;

export default meta;

type Story = StoryObj<typeof meta>;

export const Fixtures: Story = {
    play: async ({ canvasElement }) => {
        for (const { key, tone } of FIXTURES) {
            const badge = canvasElement.querySelector(`[data-fixture="${key}"] [data-tone]`);
            await expect(badge).toHaveAttribute('data-tone', tone);
        }
    },
};
