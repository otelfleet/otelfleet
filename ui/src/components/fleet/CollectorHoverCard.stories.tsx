import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { CollectorHoverCard } from './CollectorHoverCard';
import {
    DEGRADED_COLLECTOR,
    DISCONNECTED_COLLECTOR,
    FAILED_COLLECTOR,
    HEALTHY_COLLECTOR,
    NO_HEALTH_COLLECTOR,
    NO_OWN_TELEMETRY_COLLECTOR,
} from './fleetMocks';

const meta = {
    title: 'Fleet/CollectorHoverCard',
    component: CollectorHoverCard,
    args: { collector: HEALTHY_COLLECTOR },
} satisfies Meta<typeof CollectorHoverCard>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Healthy: Story = {};

export const Degraded: Story = { args: { collector: DEGRADED_COLLECTOR } };

export const Failed: Story = { args: { collector: FAILED_COLLECTOR } };

export const Disconnected: Story = { args: { collector: DISCONNECTED_COLLECTOR } };

export const NoHealth: Story = { args: { collector: NO_HEALTH_COLLECTOR } };

export const NoOwnTelemetry: Story = { args: { collector: NO_OWN_TELEMETRY_COLLECTOR } };
