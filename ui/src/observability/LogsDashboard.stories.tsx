import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { LogsDashboard } from './LogsDashboard';
import { withObservability } from './storyDecorators';

const meta = {
  title: 'Observability/LogsDashboard',
  component: LogsDashboard,
  parameters: { layout: 'fullscreen' },
  decorators: [withObservability],
} satisfies Meta<typeof LogsDashboard>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByRole('button', { name: 'Run' })).toBeInTheDocument();
  },
};
