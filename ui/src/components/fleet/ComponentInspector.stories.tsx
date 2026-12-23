import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { ComponentInspector } from './ComponentInspector';
import { DEGRADED_COLLECTOR, HEALTHY_COLLECTOR } from './fleetMocks';
import type { FleetComponent } from './fleetModel';

const find = (components: FleetComponent[], id: string) => components.find((c) => c.id === id)!;

const FAILING = find(DEGRADED_COLLECTOR.components, 'traces/exporter/otlp');

const meta = {
    title: 'Fleet/ComponentInspector',
    component: ComponentInspector,
    args: { component: FAILING },
    decorators: [(Story) => <div style={{ width: 480 }}><Story /></div>],
} satisfies Meta<typeof ComponentInspector>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Degraded: Story = {
    play: async ({ canvasElement }) => {
        const canvas = within(canvasElement);
        await expect(canvas.getAllByText(/Exporting failed/).length).toBeGreaterThan(0);
        await expect(canvas.queryByText('memory_limiter')).toBeNull();
    },
};

export const OtherComponent: Story = {
    args: { component: find(DEGRADED_COLLECTOR.components, 'traces/processor/memory_limiter') },
    play: async ({ canvasElement }) => {
        const canvas = within(canvasElement);
        await expect(canvas.getByText('memory_limiter')).toBeVisible();
        await expect(canvas.queryByText(/Exporting failed/)).toBeNull();
    },
};

export const Narrow: Story = {
    render: (args) => <div style={{ width: 280 }}><ComponentInspector {...args} /></div>,
};

export const Healthy: Story = {
    args: { component: find(HEALTHY_COLLECTOR.components, 'traces/exporter/otlp') },
};
