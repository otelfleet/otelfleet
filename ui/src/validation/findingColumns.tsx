import { Code, Text } from '@mantine/core';
import type { Finding } from '../gen/api/pkg/api/validation/v1alpha1/validation_pb';
import type { ColumnConfig } from '../components/Table';
import { Tag } from '../components/Tag';
import { Dash, FindingLevelBadge, FindingSignal, FindingSource, RelativeTime } from './FindingCells';

export function buildFindingColumns(): ColumnConfig<Finding>[] {
    return [
        {
            key: 'level',
            label: 'Level',
            render: (_: unknown, row: Finding) => <FindingLevelBadge finding={row} />,
        },
        {
            key: 'id',
            label: 'Check',
            render: (_: unknown, row: Finding) => <Code>{row.id}</Code>,
        },
        {
            key: 'signalName',
            label: 'Signal',
            render: (_: unknown, row: Finding) => <FindingSignal finding={row} />,
        },
        {
            key: 'serviceName',
            label: 'Source',
            render: (_: unknown, row: Finding) => <FindingSource finding={row} />,
        },
        {
            key: 'message',
            label: 'Message',
            render: (_: unknown, row: Finding) => <Text size="sm" ta="left">{row.message}</Text>,
        },
        {
            key: 'count',
            label: 'Count',
            render: (_: unknown, row: Finding) => <Text size="sm">{row.count.toString()}</Text>,
        },
        {
            key: 'lastSeen',
            label: 'Last seen',
            render: (_: unknown, row: Finding) => <RelativeTime ts={row.lastSeen} />,
        },
        {
            key: 'firstSeen',
            label: 'First seen',
            visible: false,
            render: (_: unknown, row: Finding) => <RelativeTime ts={row.firstSeen} />,
        },
        {
            key: 'origin',
            label: 'Origin',
            visible: false,
            render: (_: unknown, row: Finding) => (row.origin ? <Tag>{row.origin}</Tag> : <Dash />),
        },
    ];
}
