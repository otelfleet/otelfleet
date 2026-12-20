import { Tooltip } from '@mantine/core';
import {
    CollectorState as CollectorStateEnum,
    ConfigSyncStatus as ConfigSyncStatusEnum,
} from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import type {
    CollectorState,
    ComponentHealth,
    ConfigSyncStatus,
} from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import { StatusBadge, type StatusTone } from '../StatusBadge';

const collectorStateTones: Record<number, StatusTone> = {
    0: 'neutral',
    1: 'ok',
    2: 'error',
};

export const collectorStateTone = (state: CollectorState): StatusTone => collectorStateTones[state] ?? 'neutral';

export function CollectorStateBadge({ state }: { state: CollectorState }) {
    return <StatusBadge tone={collectorStateTone(state)}>{CollectorStateEnum[state] ?? 'UNKNOWN'}</StatusBadge>;
}

export function HealthBadge({ health }: { health?: ComponentHealth }) {
    if (!health) {
        return <StatusBadge tone="neutral">Unknown</StatusBadge>;
    }
    return health.healthy
        ? <StatusBadge tone="ok">Healthy</StatusBadge>
        : <StatusBadge tone="error">Unhealthy</StatusBadge>;
}

export const configSyncStatusDisplay: Record<number, { tone: StatusTone; label: string }> = {
    [ConfigSyncStatusEnum.UNKNOWN]: { tone: 'neutral', label: 'None' },
    [ConfigSyncStatusEnum.IN_SYNC]: { tone: 'ok', label: 'In Sync' },
    [ConfigSyncStatusEnum.OUT_OF_SYNC]: { tone: 'warn', label: 'Out of Sync' },
    [ConfigSyncStatusEnum.APPLYING]: { tone: 'info', label: 'Applying' },
    [ConfigSyncStatusEnum.ERROR]: { tone: 'error', label: 'Error' },
};

export function ConfigSyncStatusBadge({ status, reason }: { status?: ConfigSyncStatus; reason?: string }) {
    const { tone, label } = configSyncStatusDisplay[status ?? 0] ?? configSyncStatusDisplay[ConfigSyncStatusEnum.UNKNOWN];

    return (
        <Tooltip label={reason} disabled={!reason}>
            <StatusBadge tone={tone}>{label}</StatusBadge>
        </Tooltip>
    );
}
