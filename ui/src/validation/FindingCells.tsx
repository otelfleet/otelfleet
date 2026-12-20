import { Anchor, Code, Group, Stack, Text, Tooltip } from '@mantine/core';
import { Link } from '@tanstack/react-router';
import { timestampDate, type Timestamp } from '@bufbuild/protobuf/wkt';
import { formatDistanceToNowStrict } from 'date-fns';
import type { Finding } from '../gen/api/pkg/api/validation/v1alpha1/validation_pb';
import { StatusBadge } from '../components/StatusBadge';
import { Tag } from '../components/Tag';
import { levelDisplay } from './findings';

export const Dash = () => <Text size="sm" c="dimmed">—</Text>;

export const RelativeTime = ({ ts }: { ts?: Timestamp }) => {
    if (!ts) return <Dash />;
    const date = timestampDate(ts);
    return (
        <Tooltip label={date.toLocaleString()}>
            <Text size="sm">{formatDistanceToNowStrict(date, { addSuffix: true })}</Text>
        </Tooltip>
    );
};

export const FindingLevelBadge = ({ finding }: { finding: Finding }) => {
    const { label, tone } = levelDisplay(finding.level);
    return (
        <Group gap={4} justify="center" wrap="nowrap">
            <StatusBadge tone={finding.resolved ? 'neutral' : tone}>{label}</StatusBadge>
            {finding.resolved && <StatusBadge tone="ok">Resolved</StatusBadge>}
        </Group>
    );
};

export const FindingSource = ({ finding }: { finding: Finding }) => (
    <Stack gap={0} align="center">
        <Text size="sm">{finding.serviceName || '—'}</Text>
        {finding.agentId ? (
            <Anchor
                size="xs"
                ff="monospace"
                renderRoot={(props) => (
                    <Link to="/deployments/$agentId" params={{ agentId: finding.agentId }} {...props} />
                )}
            >
                {finding.serviceInstanceId}
            </Anchor>
        ) : (
            finding.serviceInstanceId && <Text size="xs" c="dimmed" ff="monospace">{finding.serviceInstanceId}</Text>
        )}
    </Stack>
);

export const FindingSignal = ({ finding }: { finding: Finding }) => (
    <Stack gap={0} align="center">
        <Code>{finding.signalName || '—'}</Code>
        <Text size="xs" c="dimmed">
            {[finding.signalType, finding.sampleType].filter(Boolean).join(' · ')}
        </Text>
    </Stack>
);

export function FindingContext({ finding }: { finding: Finding }) {
    const entries = Object.entries(finding.context);
    if (entries.length === 0) return null;
    return (
        <Group gap="xs" justify="center">
            {entries.map(([k, v]) => <Tag key={k}>{k}={v}</Tag>)}
        </Group>
    );
}
