import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, fn, userEvent, within } from 'storybook/test';
import { DensityControl } from './DensityControl';

const meta = {
    title: 'Fleet/DensityControl',
    component: DensityControl,
    args: { value: 'tile', onChange: fn() },
} satisfies Meta<typeof DensityControl>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
    play: async ({ canvasElement, args }) => {
        await userEvent.click(within(canvasElement).getByText('Card'));
        await expect(args.onChange).toHaveBeenCalledWith('card');
    },
};
