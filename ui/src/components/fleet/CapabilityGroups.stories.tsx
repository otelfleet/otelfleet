import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { CapabilityGroups } from './CapabilityGroups';
import { HEALTHY_COLLECTOR, NO_OWN_TELEMETRY_COLLECTOR } from './fleetMocks';

const meta = {
    title: 'Fleet/CapabilityGroups',
    component: CapabilityGroups,
    args: { capabilities: HEALTHY_COLLECTOR.capabilities },
} satisfies Meta<typeof CapabilityGroups>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Bare: Story = {
    play: async ({ canvasElement }) => {
        const canvas = within(canvasElement);
        await expect(canvas.getByText('Remote config')).toBeVisible();
        await expect(canvas.getByText('Restart')).toBeVisible();
        await expect(canvas.queryByText('Packages')).toBeNull();
        await expect(canvas.getByRole('region', { name: 'Own telemetry' })).toBeVisible();
        await expect(canvas.queryByText(/\d\/\d/)).toBeNull();
    },
};

export const Narrow: Story = {
    render: (args) => <div style={{ width: 280 }}><CapabilityGroups {...args} /></div>,
};

export const NoOwnTelemetry: Story = {
    args: { capabilities: NO_OWN_TELEMETRY_COLLECTOR.capabilities },
    play: async ({ canvasElement }) => {
        await expect(within(canvasElement).queryByRole('region', { name: 'Own telemetry' })).toBeNull();
    },
};

export const WithOther: Story = {
    args: { capabilities: [...HEALTHY_COLLECTOR.capabilities, 'ReportsFutureThing'] },
    play: async ({ canvasElement }) => {
        const canvas = within(canvasElement);
        await expect(within(canvas.getByRole('region', { name: 'Other' })).getByText('ReportsFutureThing')).toBeVisible();
    },
};

export const None: Story = { args: { capabilities: [] } };
