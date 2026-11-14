import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { MetricsPage } from './MetricsPage';
import { loadStub } from '../metrics/stubIsland';
import type { TsdbProbe } from '../metrics/useTsdbAvailable';

const probeDisabled: TsdbProbe = async () => 'disabled';
const probeAvailable: TsdbProbe = async () => 'available';

const meta = {
  title: 'Pages/MetricsPage',
  component: MetricsPage,
  parameters: { layout: 'fullscreen' },
  args: { prometheusUrl: 'http://localhost:8080/prometheus', load: loadStub },
  decorators: [
    (Story) => (
      <div style={{ display: 'flex', flexDirection: 'column', height: '80vh', padding: 24 }}>
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof MetricsPage>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Disabled: Story = {
  args: { probe: probeDisabled },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText('Metrics storage disabled')).toBeInTheDocument();
  },
};

export const Available: Story = {
  args: { probe: probeAvailable },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText(/Metrics island mounted/)).toBeInTheDocument();
  },
};
