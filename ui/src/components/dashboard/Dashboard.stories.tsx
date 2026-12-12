import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { Dashboard } from './Dashboard';
import { withObservability } from '../../observability/storyDecorators';

const meta = {
  title: 'Components/Dashboard',
  component: Dashboard,
  parameters: { layout: 'fullscreen' },
  decorators: [withObservability],
} satisfies Meta<typeof Dashboard>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Untitled: Story = {
  args: {
    graph: { type: 'timeseries', queries: ['up'] },
  },
};

export const Titled: Story = {
  args: {
    graph: {
      type: 'timeseries',
      title: 'Process CPU',
      unit: 'percent-decimal',
      legend: 'right',
      queries: [{ expr: 'rate(otelcol_process_cpu_seconds_total[5m])', legend: '{{service_instance_id}}' }],
    },
  },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText('Process CPU')).toBeInTheDocument();
  },
};

export const StackedBars: Story = {
  args: {
    graph: {
      type: 'timeseries',
      title: 'Accepted spans',
      unit: 'counts/sec',
      display: 'bar',
      stacked: true,
      thresholds: [{ value: 1000, color: '#e5484d' }],
      queries: [{ expr: 'sum by (receiver) (rate(otelcol_receiver_accepted_spans_total[5m]))', legend: '{{receiver}}' }],
    },
  },
};
