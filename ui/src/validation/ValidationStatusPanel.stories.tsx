import type { Meta, StoryObj } from '@storybook/tanstack-react';
import { CheckerState } from '../gen/api/pkg/api/validation/v1alpha1/validation_pb';
import { ValidationStatusPanel } from './ValidationStatusPanel';
import { mockStatus } from './validationMocks';

const meta = {
    title: 'Validation/ValidationStatusPanel',
    component: ValidationStatusPanel,
} satisfies Meta<typeof ValidationStatusPanel>;

export default meta;

type Story = StoryObj<typeof meta>;

export const Running: Story = { args: { status: mockStatus() } };

export const Starting: Story = {
    args: {
        status: mockStatus({
            state: CheckerState.STARTING,
            weaverVersion: '',
            lastChecked: undefined,
            lastError: 'weaver registry check: failed to clone https://github.com/open-telemetry/semantic-conventions.git: exit status 128',
        }),
    },
};

export const Lossy: Story = {
    args: {
        status: mockStatus({ observeDropped: 12n, checkSkipped: 340n, checkFailed: 2n, findingsUnattributed: 5n }),
    },
};
