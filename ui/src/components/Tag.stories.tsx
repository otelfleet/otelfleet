import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { Group } from '@mantine/core';
import { Tag } from './Tag';

const meta = {
  title: 'Components/Tag',
  component: Tag,
} satisfies Meta<typeof Tag>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = { args: { children: 'env=production' } };

export const Labels: Story = {
  render: () => (
    <Group gap="xs">
      <Tag>env=production</Tag>
      <Tag>region=us-east-1</Tag>
      <Tag>+3 more</Tag>
    </Group>
  ),
};
