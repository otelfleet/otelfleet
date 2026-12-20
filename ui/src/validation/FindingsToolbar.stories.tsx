import { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { fn } from 'storybook/test';
import { FindingsToolbar, type FindingsFilter } from './FindingsToolbar';

const meta = {
    title: 'Validation/FindingsToolbar',
    component: FindingsToolbar,
    args: {
        filter: { levels: ['violation'], includeResolved: false, search: '' },
        onFilterChange: fn(),
        onRefresh: fn(),
    },
    render: (args) => {
        const [filter, setFilter] = useState<FindingsFilter>(args.filter);
        return (
            <FindingsToolbar
                {...args}
                filter={filter}
                onFilterChange={(next) => {
                    setFilter(next);
                    args.onFilterChange(next);
                }}
            />
        );
    },
} satisfies Meta<typeof FindingsToolbar>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};

export const Refreshing: Story = { args: { refreshing: true } };
