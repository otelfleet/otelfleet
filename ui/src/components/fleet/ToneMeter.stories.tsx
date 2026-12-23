import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, fn, userEvent, within } from 'storybook/test';
import { DensityControl } from './DensityControl';
import { ToneMeter } from './ToneMeter';

const meta = {
    title: 'Fleet/ToneMeter',
    component: ToneMeter,
    args: { counts: { ok: 170, warn: 16, error: 6, neutral: 6, info: 2 } },
    decorators: [(Story) => <div style={{ width: 480 }}><Story /></div>],
} satisfies Meta<typeof ToneMeter>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
    play: async ({ canvasElement }) => {
        await expect(within(canvasElement).getByLabelText('Total')).toHaveTextContent('200');
    },
};

export const AllHealthy: Story = {
    args: { counts: { ok: 12 } },
    play: async ({ canvasElement }) => {
        await expect(within(canvasElement).getAllByText('12')).toHaveLength(1);
    },
};

export const Empty: Story = { args: { counts: {} } };

export const Clickable: Story = {
    args: { onSegmentClick: fn() },
    play: async ({ canvasElement, args }) => {
        const canvas = within(canvasElement);
        await userEvent.click(canvas.getByRole('button', { name: '16' }));
        await expect(args.onSegmentClick).toHaveBeenCalledWith('warn');
    },
};

export const Active: Story = {
    args: { activeTone: 'error', onSegmentClick: fn() },
    play: async ({ canvasElement }) => {
        const canvas = within(canvasElement);
        await expect(canvas.getByRole('button', { name: '6', pressed: true })).toHaveAttribute('data-tone', 'error');
        await expect(canvas.getByRole('button', { name: '16' })).toHaveAttribute('aria-pressed', 'false');
    },
};

export const WithRightSection: Story = {
    args: { onSegmentClick: fn(), rightSection: <DensityControl value="tile" onChange={fn()} /> },
};

export const SingleWithRightSection: Story = {
    args: { counts: { error: 1 }, rightSection: <DensityControl value="card" onChange={fn()} /> },
};
