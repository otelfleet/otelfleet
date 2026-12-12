import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, within } from 'storybook/test';
import { TimeRangeControls } from '@perses-dev/plugin-system';
import { prometheusDatasource } from './datasource';
import { ObservabilityProvider } from './ObservabilityProvider';
import { storyPrometheusUrl } from './storyDecorators';

const meta = {
  title: 'Observability/ObservabilityProvider',
  component: ObservabilityProvider,
  args: {
    datasources: [prometheusDatasource(storyPrometheusUrl)],
    children: <TimeRangeControls timeZone="local" onTimeZoneChange={() => {}} />,
  },
} satisfies Meta<typeof ObservabilityProvider>;

export default meta;

type Story = StoryObj<typeof meta>;

export const WithTimeRangeControls: Story = {
  play: async ({ canvasElement }) => {
    await expect(await within(canvasElement).findByText(/Last 1 hour/i)).toBeInTheDocument();
  },
};
