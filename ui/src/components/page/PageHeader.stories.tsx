import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { Button } from '@mantine/core';
import { ArrowRightIcon } from '@radix-ui/react-icons';
import { PageHeader } from './PageHeader';

const meta = {
  title: 'Page/PageHeader',
  component: PageHeader,
  parameters: { layout: 'padded' },
} satisfies Meta<typeof PageHeader>;

export default meta;

type Story = StoryObj<typeof meta>;

export const TitleOnly: Story = { args: { title: 'Overview' } };

export const WithSubtitle: Story = {
  args: {
    title: 'Deployments',
    subtitle: 'OpenTelemetry collectors managed by this fleet.',
  },
};

export const WithActions: Story = {
  args: {
    title: 'API tokens',
    subtitle: 'Bootstrap tokens collectors use to join the fleet.',
    actions: <Button rightSection={<ArrowRightIcon />}>Create token</Button>,
  },
};
