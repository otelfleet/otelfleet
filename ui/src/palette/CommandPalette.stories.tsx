import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { fn } from 'storybook/test';
import { BackpackIcon, DashboardIcon, IdCardIcon, LayersIcon, RocketIcon } from '@radix-ui/react-icons';
import { CommandPalette } from './CommandPalette';
import { PaletteTrigger } from './PaletteTrigger';
import { palette } from './store';
import { hash, param } from './steps';
import { collectorTabSource, entityTypeSource } from './sources';
import type { PaletteRoute, PaletteSource } from './types';

const fakeCollectorSource: PaletteSource = {
  label: 'Collector',
  load: async () => {
    await new Promise((resolve) => setTimeout(resolve, 400));
    return [
      { value: 'a1b2c3', label: 'gateway-eu-west', description: 'a1b2c3' },
      { value: 'd4e5f6', label: 'gateway-us-east', description: 'd4e5f6' },
      { value: '0f9e8d', label: 'node-collector-42', description: '0f9e8d' },
    ];
  },
};

const failingSource: PaletteSource = {
  label: 'Token',
  load: () => Promise.reject(new Error('permission denied')),
};

const routes: PaletteRoute[] = [
  { id: '/', fullPath: '/', palette: { label: 'Overview', group: 'General', icon: DashboardIcon } },
  { id: '/tokens', fullPath: '/tokens', palette: { label: 'API tokens', group: 'Management', icon: IdCardIcon } },
  {
    id: '/tokens/$tokenId',
    fullPath: '/tokens/$tokenId',
    palette: { label: 'API token', group: 'Management', icon: IdCardIcon, steps: [param('tokenId', failingSource)] },
  },
  {
    id: '/resources/$type',
    fullPath: '/resources/$type',
    palette: { label: 'Resources', group: 'Configs', icon: LayersIcon, steps: [param('type', entityTypeSource)], inline: true },
  },
  { id: '/deployments', fullPath: '/deployments', palette: { label: 'Deployments', group: 'Collectors', icon: RocketIcon } },
  {
    id: '/deployments/$agentId',
    fullPath: '/deployments/$agentId',
    palette: {
      label: 'Collector',
      group: 'Collectors',
      icon: BackpackIcon,
      steps: [param('agentId', fakeCollectorSource), hash(collectorTabSource, { optional: true })],
    },
  },
];

const meta = {
  title: 'Palette/CommandPalette',
  component: CommandPalette,
  args: { routes, onNavigate: fn() },
  render: (args) => (
    <>
      <PaletteTrigger />
      <CommandPalette {...args} />
    </>
  ),
} satisfies Meta<typeof CommandPalette>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Closed: Story = {};

export const Opened: Story = {
  play: () => palette.open(),
};
