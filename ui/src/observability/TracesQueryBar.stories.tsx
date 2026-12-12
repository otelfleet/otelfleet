import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, fn, userEvent, within } from 'storybook/test';
import { DEFAULT_SEARCH_LIMIT } from '@perses-dev/tempo-plugin';
import { TracesQueryBar } from './TracesQueryBar';
import { withObservability } from './storyDecorators';

const meta = {
  title: 'Observability/TracesQueryBar',
  component: TracesQueryBar,
  decorators: [withObservability],
  args: {
    query: '{ resource.service.name = "otelfleet" }',
    limit: DEFAULT_SEARCH_LIMIT,
    onQueryChange: fn(),
    onLimitChange: fn(),
    onRun: fn(),
  },
} satisfies Meta<typeof TracesQueryBar>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByRole('button', { name: 'Run' }));
    await expect(args.onRun).toHaveBeenCalled();
  },
};
