import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, fn, userEvent, within } from 'storybook/test';
import { HeatmapCell } from './HeatmapCell';
import {
    DEGRADED_COLLECTOR,
    DISCONNECTED_COLLECTOR,
    FAILED_COLLECTOR,
    HEALTHY_COLLECTOR,
    mockCollector,
} from './fleetMocks';
import { ConfigSyncStatus } from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';

const meta = {
    title: 'Fleet/HeatmapCell',
    component: HeatmapCell,
    args: { collector: HEALTHY_COLLECTOR, density: 'tile', selected: false, onClick: fn() },
    decorators: [(Story) => <div style={{ width: 300 }}><Story /></div>],
} satisfies Meta<typeof HeatmapCell>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Tile: Story = {
    play: async ({ canvasElement, args }) => {
        await userEvent.click(within(canvasElement).getByRole('button'));
        await expect(args.onClick).toHaveBeenCalled();
    },
};

export const TileDegraded: Story = {
    args: { collector: DEGRADED_COLLECTOR },
    play: async ({ canvasElement }) => {
        const stripes = canvasElement.querySelectorAll('[data-signal]');
        await expect([...stripes].map((s) => s.getAttribute('data-tone'))).toEqual(['error', 'ok', 'ok']);
    },
};

export const TileFailed: Story = { args: { collector: FAILED_COLLECTOR } };

export const TileDisconnected: Story = {
    args: { collector: DISCONNECTED_COLLECTOR },
    play: async ({ canvasElement }) => {
        for (const stripe of canvasElement.querySelectorAll('[data-signal]')) {
            await expect(stripe).toHaveAttribute('data-missing');
        }
    },
};

export const TileOutOfSync: Story = {
    args: { collector: mockCollector({ sync: { status: ConfigSyncStatus.OUT_OF_SYNC } }) },
    play: async ({ canvasElement }) => {
        await expect(canvasElement.querySelector('[data-sync="OUT_OF_SYNC"]')).toHaveAttribute('data-tone', 'warn');
    },
};

export const TileSelected: Story = { args: { selected: true } };

export const Dot: Story = { args: { density: 'dot' } };

export const DotFailed: Story = { args: { density: 'dot', collector: FAILED_COLLECTOR } };

export const Card: Story = { args: { density: 'card', collector: DEGRADED_COLLECTOR } };
