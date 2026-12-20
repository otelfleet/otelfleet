import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { TracesDashboard } from './TracesDashboard';
import { withObservability } from './storyDecorators';

const meta = {
  title: 'Observability/TracesDashboard',
  component: TracesDashboard,
  parameters: { layout: 'fullscreen' },
  decorators: [withObservability],
} satisfies Meta<typeof TracesDashboard>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByRole('button', { name: 'Run' })).toBeInTheDocument();
  },
};
