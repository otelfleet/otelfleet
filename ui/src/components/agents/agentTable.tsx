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
import { StatusBadge } from '../StatusBadge';
import { collectorStateTone, configSyncStatusDisplay } from './agentStatus';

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

export function ConfigSyncStatusBadge({ status, reason }: { status?: ConfigSyncStatus; reason?: string }) {
    const { tone, label } = configSyncStatusDisplay[status ?? 0] ?? configSyncStatusDisplay[ConfigSyncStatusEnum.UNKNOWN];

    return (
        <Tooltip label={reason} disabled={!reason}>
            <StatusBadge tone={tone}>{label}</StatusBadge>
        </Tooltip>
    );
}
