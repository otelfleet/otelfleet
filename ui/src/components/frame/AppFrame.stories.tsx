import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { ActionIcon, NavLink, Paper, Stack, Text } from '@mantine/core';
import { DashboardIcon, GearIcon, MoonIcon, RocketIcon } from '@radix-ui/react-icons';
import { AppFrame } from './AppFrame';
import { PageColumn } from '../page/PageColumn';
import { PageHeader } from '../page/PageHeader';

const meta = {
  title: 'Frame/AppFrame',
  component: AppFrame,
  parameters: { layout: 'fullscreen' },
} satisfies Meta<typeof AppFrame>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {
  args: {
    logo: <img src="/otelfleet.png" alt="otelfleet" />,
    headerActions: (
      <ActionIcon variant="default" size="lg" radius="xl" aria-label="Toggle color scheme">
        <MoonIcon />
      </ActionIcon>
    ),
    nav: (
      <Stack gap={2}>
        <NavLink label="Overview" leftSection={<DashboardIcon />} active />
        <NavLink label="Deployments" leftSection={<RocketIcon />} />
        <NavLink label="Management" leftSection={<GearIcon />} />
      </Stack>
    ),
    children: (
      <PageColumn>
        <PageHeader title="Overview" subtitle="Collector connectivity and recent fleet events." />
        <Paper p="md" style={{ flex: 1 }}>
          <Text c="dimmed">Page content</Text>
        </Paper>
      </PageColumn>
    ),
  },
};
