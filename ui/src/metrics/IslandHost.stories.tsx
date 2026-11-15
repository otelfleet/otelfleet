import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import type { MetricsMountOptions } from '../../metrics/src/contract';
import { IslandHost } from './IslandHost';
import { loadFailing, loadNever, loadStub } from './stubIsland';

const MetricsIslandHost = IslandHost<MetricsMountOptions>;

const meta = {
  title: 'Metrics/IslandHost',
  component: MetricsIslandHost,
  parameters: { layout: 'fullscreen' },
  args: {
    load: loadStub<MetricsMountOptions>('Metrics'),
    options: { prometheusUrl: 'http://localhost:8080/prometheus' },
    errorTitle: 'Could not load metrics',
  },
  decorators: [
    (Story) => (
      <div style={{ display: 'flex', flexDirection: 'column', height: '60vh' }}>
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof MetricsIslandHost>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Loading: Story = { args: { load: loadNever } };

export const LoadError: Story = {
  args: { load: loadFailing },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText('Could not load metrics')).toBeInTheDocument();
  },
};

export const Mounted: Story = {
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText(/Metrics island mounted/)).toBeInTheDocument();
  },
};
