import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { SignalHealthStrip } from './SignalHealthStrip';
import { DEGRADED_COLLECTOR, FAILED_COLLECTOR, HEALTHY_COLLECTOR, NO_HEALTH_COLLECTOR } from './fleetMocks';

const meta = {
    title: 'Fleet/SignalHealthStrip',
    component: SignalHealthStrip,
    args: { collector: DEGRADED_COLLECTOR },
} satisfies Meta<typeof SignalHealthStrip>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Bare: Story = {
    play: async ({ canvasElement }) => {
        await expect(within(canvasElement).getByText('Traces 4/5')).toHaveAttribute('data-tone', 'error');
        await expect(within(canvasElement).getByText('Logs 4/4')).toHaveAttribute('data-tone', 'ok');
    },
};

export const Narrow: Story = {
    render: (args) => <div style={{ width: 280 }}><SignalHealthStrip {...args} /></div>,
};

export const Healthy: Story = { args: { collector: HEALTHY_COLLECTOR } };

export const Failed: Story = { args: { collector: FAILED_COLLECTOR } };

export const NoHealth: Story = {
    args: { collector: NO_HEALTH_COLLECTOR },
    play: async ({ canvasElement }) => {
        await expect(within(canvasElement).getByText('Traces —')).toHaveAttribute('data-tone', 'neutral');
    },
};
