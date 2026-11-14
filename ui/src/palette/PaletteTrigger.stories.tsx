import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { PaletteTrigger } from './PaletteTrigger';

const meta = {
  title: 'Palette/PaletteTrigger',
  component: PaletteTrigger,
} satisfies Meta<typeof PaletteTrigger>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {};
