import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { expect, fn, userEvent, within } from 'storybook/test';
import { useRouterContext } from '@perses-dev/plugin-system';
import { TraceRouterProvider } from './TraceRouterProvider';

function TraceLinkProbe() {
  const { RouterComponent } = useRouterContext();
  if (!RouterComponent) return null;
  return <RouterComponent to="?traceId=abc123&spanId=def456">Open trace</RouterComponent>;
}

const meta = {
  title: 'Observability/TraceRouterProvider',
  component: TraceRouterProvider,
  args: { onSelect: fn(), children: <TraceLinkProbe /> },
} satisfies Meta<typeof TraceRouterProvider>;

export default meta;

type Story = StoryObj<typeof meta>;

export const PlainClickSelects: Story = {
  play: async ({ canvasElement, args }) => {
    await userEvent.click(within(canvasElement).getByText('Open trace'));
    await expect(args.onSelect).toHaveBeenCalledWith({ traceId: 'abc123', spanId: 'def456' });
  },
};
