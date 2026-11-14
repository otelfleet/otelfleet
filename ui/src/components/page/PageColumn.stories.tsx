import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { Paper, Text } from '@mantine/core';
import { PageColumn } from './PageColumn';
import { PageHeader } from './PageHeader';

const meta = {
  title: 'Page/PageColumn',
  component: PageColumn,
  parameters: { layout: 'fullscreen' },
  decorators: [
    (Story) => (
      <div style={{ display: 'flex', flexDirection: 'column', height: '100vh', overflowX: 'hidden', background: 'var(--fleet-canvas)' }}>
        <Story />
      </div>
    ),
  ],
} satisfies Meta<typeof PageColumn>;

export default meta;

type Story = StoryObj<typeof meta>;

export const WithPanel: Story = {
  args: {
    children: (
      <>
        <PageHeader title="Overview" subtitle="Collector connectivity and recent fleet events." />
        <Paper p="md" style={{ flex: 1 }}>
          <Text c="dimmed">Data panels stay on a solid base background.</Text>
        </Paper>
      </>
    ),
  },
};
