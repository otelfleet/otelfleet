import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, userEvent, within } from 'storybook/test';
import { FleetExplorer } from './FleetExplorer';
import { mockFleet } from './fleetMocks';
import { collectorTone, sortExceptionsFirst } from './fleetModel';

const FLEET = mockFleet({ seed: 5, count: 120, distribution: { ok: 80, warn: 10, error: 6, neutral: 3, info: 1 } });

const meta = {
    title: 'Fleet/FleetExplorer',
    component: FleetExplorer,
    args: { collectors: FLEET, groupBy: 'region' },
    parameters: { layout: 'fullscreen' },
    decorators: [
        (Story) => (
            <div style={{ display: 'flex', height: '100vh', padding: 16, boxSizing: 'border-box' }}>
                <Story />
            </div>
        ),
    ],
} satisfies Meta<typeof FleetExplorer>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
    play: async ({ canvasElement }) => {
        const canvas = within(canvasElement);
        await expect(canvas.queryByRole('complementary')).toBeNull();

        await userEvent.click(canvas.getByTitle(/^error:/));
        const cells = canvas.getAllByRole('button', { name: /, error$/ });
        const errored = sortExceptionsFirst(FLEET).filter((c) => collectorTone(c) === 'error');
        await expect(cells).toHaveLength(errored.length);

        await userEvent.click(cells[0]);
        const pane = canvas.getByRole('complementary');
        await expect(within(pane).getByText(errored[0].name)).toBeVisible();
        await expect(within(pane).getByRole('region', { name: 'Own telemetry' })).toBeVisible();
    },
};

export const CloseButton: Story = {
    play: async ({ canvasElement }) => {
        const canvas = within(canvasElement);
        await userEvent.click(canvas.getAllByRole('button', { name: /, error$/ })[0]);
        await userEvent.click(canvas.getByRole('button', { name: 'Close collector' }));
        await expect(canvas.queryByRole('complementary')).toBeNull();
    },
};

export const CloseOnEscape: Story = {
    play: async ({ canvasElement }) => {
        const canvas = within(canvasElement);
        await userEvent.click(canvas.getAllByRole('button', { name: /, error$/ })[0]);
        await expect(canvas.getByRole('complementary')).toBeVisible();
        await userEvent.keyboard('{Escape}');
        await expect(canvas.queryByRole('complementary')).toBeNull();
    },
};

export const Ungrouped: Story = { args: { groupBy: undefined } };

export const Empty: Story = { args: { collectors: [] } };
