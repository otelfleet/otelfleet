import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { MetricsDashboard } from './MetricsDashboard';
import { withObservability, storyPrometheusUrl } from './storyDecorators';

const meta = {
  title: 'Observability/MetricsDashboard',
  component: MetricsDashboard,
  parameters: { layout: 'fullscreen' },
  decorators: [withObservability],
  args: { prometheusUrl: storyPrometheusUrl },
} satisfies Meta<typeof MetricsDashboard>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByRole('button', { name: 'Run' })).toBeInTheDocument();
  },
};
