import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { CollectorCard } from './CollectorCard';
import {
    DEGRADED_COLLECTOR,
    DISCONNECTED_COLLECTOR,
    FAILED_COLLECTOR,
    HEALTHY_COLLECTOR,
    NO_HEALTH_COLLECTOR,
    NO_OWN_TELEMETRY_COLLECTOR,
} from './fleetMocks';

const meta = {
    title: 'Fleet/CollectorCard',
    component: CollectorCard,
    args: { collector: HEALTHY_COLLECTOR },
    decorators: [(Story) => <div style={{ width: 320 }}><Story /></div>],
} satisfies Meta<typeof CollectorCard>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Healthy: Story = {};

export const Degraded: Story = { args: { collector: DEGRADED_COLLECTOR } };

export const Failed: Story = {
    args: { collector: FAILED_COLLECTOR },
    play: async ({ canvasElement }) => {
        await expect(within(canvasElement).getByText(FAILED_COLLECTOR.lastError!)).toBeVisible();
    },
};

export const Disconnected: Story = {
    args: { collector: DISCONNECTED_COLLECTOR },
    play: async ({ canvasElement }) => {
        await expect(within(canvasElement).getByText('Disconnected')).toHaveAttribute('data-tone', 'error');
    },
};

export const NoHealth: Story = { args: { collector: NO_HEALTH_COLLECTOR } };

export const NoOwnTelemetry: Story = { args: { collector: NO_OWN_TELEMETRY_COLLECTOR } };

export const Expanded: Story = { args: { collector: DEGRADED_COLLECTOR, expanded: true } };
