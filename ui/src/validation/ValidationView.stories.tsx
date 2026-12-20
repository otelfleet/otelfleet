import { useState } from 'react';
import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { fn } from 'storybook/test';
import { CheckerState } from '../gen/api/pkg/api/validation/v1alpha1/validation_pb';
import type { FindingsFilter } from './FindingsToolbar';
import { ValidationView } from './ValidationPage';
import { MOCK_FINDINGS, mockStatus } from './validationMocks';

const meta = {
    title: 'Validation/ValidationView',
    component: ValidationView,
    args: {
        state: { kind: 'ready', status: mockStatus(), findings: MOCK_FINDINGS },
        filter: { levels: [], includeResolved: true, search: '' },
        onFilterChange: fn(),
        onRefresh: fn(),
    },
    render: (args) => {
        const [filter, setFilter] = useState<FindingsFilter>(args.filter);
        return <ValidationView {...args} filter={filter} onFilterChange={setFilter} />;
    },
} satisfies Meta<typeof ValidationView>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Ready: Story = {};

export const NoFindings: Story = {
    args: { state: { kind: 'ready', status: mockStatus(), findings: [] } },
};

export const Starting: Story = {
    args: {
        state: {
            kind: 'ready',
            status: mockStatus({ state: CheckerState.STARTING, weaverVersion: '', lastChecked: undefined, lastError: 'exec: plugins/plugin_weaver: permission denied' }),
            findings: [],
        },
    },
};

export const Disabled: Story = { args: { state: { kind: 'disabled' } } };

export const LoadError: Story = {
    args: { error: 'upstream connect error or disconnect/reset before headers' },
};
