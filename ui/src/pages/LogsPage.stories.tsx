import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import type { LogsMountOptions } from '../../metrics/src/contract';
import { LogsPage } from './LogsPage';
import { loadStub } from '../metrics/stubIsland';
import type { BackendProbe } from '../metrics/useBackendAvailable';

const probeDisabled: BackendProbe = async () => 'disabled';
const probeAvailable: BackendProbe = async () => 'available';
const probeError: BackendProbe = async () => 'error';

const meta = {
  title: 'Pages/LogsPage',
  component: LogsPage,
  parameters: { layout: 'fullscreen' },
  args: { victoriaLogsUrl: 'http://localhost:8080/victorialogs', load: loadStub<LogsMountOptions>('Logs') },
  decorators: [
    (Story) => (
      <div style={{ display: 'flex', flexDirection: 'column', height: '80vh', padding: 24 }}>
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof LogsPage>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Disabled: Story = {
  args: { probe: probeDisabled },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText('Logs storage disabled')).toBeInTheDocument();
  },
};

export const Unavailable: Story = {
  args: { probe: probeError },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText('Logs storage unavailable')).toBeInTheDocument();
  },
};

export const Available: Story = {
  args: { probe: probeAvailable },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText(/Logs island mounted/)).toBeInTheDocument();
  },
};
