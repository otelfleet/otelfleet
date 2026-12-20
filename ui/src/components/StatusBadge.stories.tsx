import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { Group } from '@mantine/core';
import { StatusBadge } from './StatusBadge';

const meta = {
  title: 'Components/StatusBadge',
  component: StatusBadge,
  argTypes: {
    tone: { control: 'select', options: ['neutral', 'ok', 'warn', 'info', 'error'] },
  },
} satisfies Meta<typeof StatusBadge>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Ok: Story = { args: { tone: 'ok', children: 'Healthy' } };
export const Warn: Story = { args: { tone: 'warn', children: 'Out of Sync' } };
export const Info: Story = { args: { tone: 'info', children: 'Applying' } };
export const Error: Story = { args: { tone: 'error', children: 'Unhealthy' } };
export const Neutral: Story = { args: { tone: 'neutral', children: 'Unknown' } };

export const AllTones: Story = {
  args: { tone: 'ok' },
  render: () => (
    <Group gap="sm">
      <StatusBadge tone="ok">CONNECTED</StatusBadge>
      <StatusBadge tone="warn">Out of Sync</StatusBadge>
      <StatusBadge tone="info">Applying</StatusBadge>
      <StatusBadge tone="error">DISCONNECTED</StatusBadge>
      <StatusBadge tone="neutral">UNKNOWN</StatusBadge>
    </Group>
  ),
};
