import type { ReactNode } from 'react';
import { Code, Group, Paper, Stack, Text } from '@mantine/core';
import { CheckerState, type ValidationStatus } from '../gen/api/pkg/api/validation/v1alpha1/validation_pb';
import { StatusBadge, type StatusTone } from '../components/StatusBadge';
import { RelativeTime } from './FindingCells';

const checkerStateDisplay: Record<CheckerState, { label: string; tone: StatusTone }> = {
    [CheckerState.UNSPECIFIED]: { label: 'Unknown', tone: 'neutral' },
    [CheckerState.STARTING]: { label: 'Starting', tone: 'warn' },
    [CheckerState.RUNNING]: { label: 'Running', tone: 'ok' },
};

const Field = ({ label, children }: { label: string; children: ReactNode }) => (
    <Stack gap={4}>
        <Text size="xs" c="dimmed">{label}</Text>
        {children}
    </Stack>
);

const Counter = ({ label, value }: { label: string; value: bigint }) => (
    <Field label={label}>
        <Text size="sm" fw={500} c={value > 0n ? 'var(--status-warn)' : undefined}>{value.toString()}</Text>
    </Field>
);

export function ValidationStatusPanel({ status }: { status: ValidationStatus }) {
    const state = checkerStateDisplay[status.state] ?? checkerStateDisplay[CheckerState.UNSPECIFIED];
    return (
        <Paper p="md" withBorder>
            <Stack gap="md">
                <Group gap="xl" align="flex-start">
                    <Field label="Checker">
                        <StatusBadge tone={state.tone}>{state.label}</StatusBadge>
                    </Field>
                    <Field label="Weaver">
                        <Text size="sm">{status.weaverVersion || '—'}</Text>
                    </Field>
                    <Field label="Registry">
                        <Code>{status.registry || '—'}</Code>
                    </Field>
                    <Field label="Last check">
                        <RelativeTime ts={status.lastChecked} />
                    </Field>
                    <Counter label="Dropped exports" value={status.observeDropped} />
                    <Counter label="Skipped checks" value={status.checkSkipped} />
                    <Counter label="Failed checks" value={status.checkFailed} />
                    <Counter label="Unattributed findings" value={status.findingsUnattributed} />
                </Group>
                {status.lastError && (
                    <Field label="Last error">
                        <Text size="sm" c="var(--status-error)" ff="monospace" style={{ whiteSpace: 'pre-wrap', wordBreak: 'break-word' }}>
                            {status.lastError}
                        </Text>
                    </Field>
                )}
            </Stack>
        </Paper>
    );
}
