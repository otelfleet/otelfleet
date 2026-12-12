import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { TracesPage } from './TracesPage';
import type { BackendProbe } from '../observability/useBackendAvailable';

const probeDisabled: BackendProbe = async () => 'disabled';
const probeAvailable: BackendProbe = async () => 'available';
const probeError: BackendProbe = async () => 'error';

const meta = {
  title: 'Pages/TracesPage',
  component: TracesPage,
  parameters: { layout: 'fullscreen' },
  args: { victoriaTracesUrl: 'http://localhost:8080/victoriatraces' },
  decorators: [
    (Story) => (
      <div style={{ display: 'flex', flexDirection: 'column', height: '80vh', padding: 24 }}>
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof TracesPage>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Disabled: Story = {
  args: { probe: probeDisabled },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText('Traces storage disabled')).toBeInTheDocument();
  },
};

export const Unavailable: Story = {
  args: { probe: probeError },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText('Traces storage unavailable')).toBeInTheDocument();
  },
};

export const Available: Story = {
  args: { probe: probeAvailable },
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByRole('button', { name: 'Run' })).toBeInTheDocument();
  },
};
