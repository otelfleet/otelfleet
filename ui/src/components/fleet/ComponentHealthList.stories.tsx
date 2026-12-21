import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, fn, userEvent, within } from 'storybook/test';
import { ComponentHealthList } from './ComponentHealthList';
import { DEGRADED_COLLECTOR, FAILED_COLLECTOR, HEALTHY_COLLECTOR } from './fleetMocks';

const meta = {
    title: 'Fleet/ComponentHealthList',
    component: ComponentHealthList,
    args: { components: FAILED_COLLECTOR.components, onSelect: fn() },
} satisfies Meta<typeof ComponentHealthList>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Bare: Story = {
    play: async ({ canvasElement, args }) => {
        const canvas = within(canvasElement);
        const failed = canvas.getAllByText('StatusRecoverableError');
        const healthyRow = canvas.getByRole('button', { name: /healthy/ });
        await expect(failed).toHaveLength(2);
        for (const badge of failed) {
            await expect(badge.compareDocumentPosition(healthyRow) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
        }
        await expect(canvas.queryAllByText('StatusOK')).toHaveLength(0);

        await userEvent.click(healthyRow);
        await expect(canvas.getAllByText('StatusOK').length).toBeGreaterThan(0);
        await expect(healthyRow).toHaveAttribute('aria-expanded', 'true');

        await userEvent.click(canvas.getAllByText('otlp')[0]);
        await expect(args.onSelect).toHaveBeenCalled();
    },
};

export const Narrow: Story = {
    render: (args) => <div style={{ width: 280 }}><ComponentHealthList {...args} /></div>,
};

export const Degraded: Story = { args: { components: DEGRADED_COLLECTOR.components } };

export const AllHealthy: Story = { args: { components: HEALTHY_COLLECTOR.components } };

export const Empty: Story = { args: { components: [] } };
