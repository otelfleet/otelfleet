import { ConfigSyncStatus as ConfigSyncStatusEnum } from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import type { CollectorState } from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import type { StatusTone } from '../StatusBadge';

const collectorStateTones: Record<number, StatusTone> = {
    0: 'neutral',
    1: 'ok',
    2: 'error',
};

export const collectorStateTone = (state: CollectorState): StatusTone => collectorStateTones[state] ?? 'neutral';

export const configSyncStatusDisplay: Record<number, { tone: StatusTone; label: string }> = {
    [ConfigSyncStatusEnum.UNKNOWN]: { tone: 'neutral', label: 'None' },
    [ConfigSyncStatusEnum.IN_SYNC]: { tone: 'ok', label: 'In Sync' },
    [ConfigSyncStatusEnum.OUT_OF_SYNC]: { tone: 'warn', label: 'Out of Sync' },
    [ConfigSyncStatusEnum.APPLYING]: { tone: 'info', label: 'Applying' },
    [ConfigSyncStatusEnum.ERROR]: { tone: 'error', label: 'Error' },
};
