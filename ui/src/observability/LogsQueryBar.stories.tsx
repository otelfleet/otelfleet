import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, fn, userEvent, within } from 'storybook/test';
import { LogsQueryBar } from './LogsQueryBar';
import { withObservability } from './storyDecorators';

const meta = {
  title: 'Observability/LogsQueryBar',
  component: LogsQueryBar,
  decorators: [withObservability],
  args: { draft: 'error', onDraftChange: fn(), onRun: fn() },
} satisfies Meta<typeof LogsQueryBar>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Run' }));
    await expect(args.onRun).toHaveBeenCalled();
  },
};
