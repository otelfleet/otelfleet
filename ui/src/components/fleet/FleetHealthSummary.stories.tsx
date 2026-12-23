import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, fn, userEvent, within } from 'storybook/test';
import { FleetHealthSummary } from './FleetHealthSummary';
import { mockFleet } from './fleetMocks';
import { fleetRollup } from './fleetModel';

const FLEET = mockFleet({ seed: 7, count: 200 });

const meta = {
    title: 'Fleet/FleetHealthSummary',
    component: FleetHealthSummary,
    args: { collectors: FLEET, onToneClick: fn() },
    decorators: [(Story) => <div style={{ width: 480 }}><Story /></div>],
} satisfies Meta<typeof FleetHealthSummary>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
    play: async ({ canvasElement, args }) => {
        const counts = fleetRollup(FLEET);
        await userEvent.click(within(canvasElement).getByRole('button', { name: String(counts.error) }));
        await expect(args.onToneClick).toHaveBeenCalledWith('error');
    },
};

export const Filtered: Story = {
    args: { activeTone: 'warn' },
    play: async ({ canvasElement }) => {
        await expect(canvasElement.querySelector('[data-tone="warn"]')).toHaveAttribute('aria-pressed', 'true');
    },
};

export const Small: Story = { args: { collectors: mockFleet({ seed: 3, count: 12 }) } };

export const Single: Story = { args: { collectors: mockFleet({ seed: 3, count: 1 }) } };

export const Empty: Story = { args: { collectors: [] } };
