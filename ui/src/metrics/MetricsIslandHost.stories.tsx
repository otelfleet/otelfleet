import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { MetricsIslandHost } from './MetricsIslandHost';
import { loadFailing, loadNever, loadStub } from './stubIsland';

const meta = {
  title: 'Metrics/MetricsIslandHost',
  component: MetricsIslandHost,
  parameters: { layout: 'fullscreen' },
  args: { prometheusUrl: 'http://localhost:8080/prometheus' },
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
  args: { load: loadStub },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText(/Metrics island mounted/)).toBeInTheDocument();
  },
};
