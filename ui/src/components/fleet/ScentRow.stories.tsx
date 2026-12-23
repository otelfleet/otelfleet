import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { ScentRow } from './ScentRow';

const meta = {
    title: 'Fleet/ScentRow',
    component: ScentRow,
    args: { label: 'Components', summary: '12 healthy · 1 failed', tone: 'error' },
    decorators: [(Story) => <div style={{ width: 320 }}><Story /></div>],
} satisfies Meta<typeof ScentRow>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Default: Story = {};

export const Ok: Story = { args: { summary: '13 healthy', tone: 'ok' } };

export const NoTone: Story = { args: { tone: undefined } };

export const Truncated: Story = {
    args: { summary: 'exporter otlp: connection refused to https://otel.example.com:4317 after 3 retries' },
};
