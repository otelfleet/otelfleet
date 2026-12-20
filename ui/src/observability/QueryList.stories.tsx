import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, fn, userEvent, within } from 'storybook/test';
import { QueryList } from './QueryList';
import { storyPrometheusUrl, withObservability } from './storyDecorators';

const meta = {
  title: 'Observability/QueryList',
  component: QueryList,
  decorators: [withObservability],
  args: {
    prometheusUrl: storyPrometheusUrl,
    drafts: ['up'],
    onDraftsChange: fn(),
    onRun: fn(),
  },
} satisfies Meta<typeof QueryList>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Single: Story = {
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await expect(canvas.getByRole('button', { name: 'Remove query' })).toBeDisabled();
    await userEvent.click(canvas.getByRole('button', { name: 'Run' }));
    await expect(args.onRun).toHaveBeenCalled();
  },
};

export const Multiple: Story = {
  args: { drafts: ['up', 'rate(otelcol_receiver_accepted_spans_total[5m])'] },
  play: async ({ canvasElement, args }) => {
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getAllByRole('button', { name: 'Remove query' })[0]);
    await expect(args.onDraftsChange).toHaveBeenCalledWith(['rate(otelcol_receiver_accepted_spans_total[5m])']);
  },
};
