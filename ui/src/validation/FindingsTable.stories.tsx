import type { Meta, StoryObj } from '@storybook/tanstack-react';
import type { Finding } from '../gen/api/pkg/api/validation/v1alpha1/validation_pb';
import { Table } from '../components/Table';
import { buildFindingColumns } from './findingColumns';
import { FindingContext } from './FindingCells';
import { findingKey } from './findings';
import { MOCK_FINDINGS } from './validationMocks';

const meta = {
    title: 'Validation/FindingsTable',
    render: (args) => <Table<Finding> {...args} />,
    args: {
        title: 'Findings',
        data: MOCK_FINDINGS,
        columns: buildFindingColumns(),
        rowKey: findingKey,
        expandedContent: (row: Finding) => <FindingContext finding={row} />,
    },
} satisfies Meta<React.ComponentProps<typeof Table<Finding>>>;

export default meta;
type Story = StoryObj<typeof meta>;

export const Default: Story = {};

export const Empty: Story = { args: { data: [] } };
