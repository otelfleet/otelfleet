import {
    CollectorState,
    ConfigSyncStatus,
} from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import type {
    CollectorView,
    ComponentHealth,
    KeyValue,
} from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import type { StatusTone } from '../StatusBadge';
import { collectorStateTone } from '../agents/agentStatus';

export type Signal = 'traces' | 'metrics' | 'logs';

export interface FleetComponent {
    id: string;
    kind: string;
    name: string;
    pipeline?: string;
    signal?: Signal;
    tone: StatusTone;
    status: string;
    lastError?: string;
    statusTime?: Date;
}

export interface FleetCollector {
    id: string;
    instanceId?: string;
    name: string;
    platform?: { os?: string; arch?: string };
    version?: string;
    labels: Record<string, string>;
    connection: CollectorState;
    sync: { status: ConfigSyncStatus; reason?: string };
    healthy?: boolean;
    lastError?: string;
    components: FleetComponent[];
    capabilities: string[];
}

const SIGNALS: Signal[] = ['traces', 'metrics', 'logs'];

const TONE_ORDER: StatusTone[] = ['error', 'warn', 'info', 'neutral', 'ok'];

const toneRank = (tone: StatusTone) => TONE_ORDER.indexOf(tone);

const worstTone = (tones: StatusTone[]): StatusTone =>
    tones.reduce<StatusTone>((worst, tone) => (toneRank(tone) < toneRank(worst) ? tone : worst), 'ok');

function signalOf(pipeline: string): Signal | undefined {
    const prefix = pipeline.split('/', 1)[0];
    return SIGNALS.find((s) => s === prefix);
}

function nanosToDate(nanos: bigint): Date | undefined {
    return nanos > 0n ? new Date(Number(nanos / 1_000_000n)) : undefined;
}

export function flattenComponents(
    health: { [key: string]: ComponentHealth } | undefined,
    pipeline?: string,
): FleetComponent[] {
    return Object.entries(health ?? {}).flatMap(([key, child]) => {
        const split = key.indexOf(':');
        const kind = split < 0 ? key : key.slice(0, split);
        const name = split < 0 ? '' : key.slice(split + 1);
        const isPipeline = kind === 'pipeline';
        const scope = isPipeline ? name : pipeline;
        const component: FleetComponent = {
            id: scope && !isPipeline ? `${scope}/${kind}/${name}` : `${kind}/${name}`,
            kind,
            name,
            pipeline: scope,
            signal: scope ? signalOf(scope) : undefined,
            tone: child.healthy ? 'ok' : 'error',
            status: child.status,
            lastError: child.lastError || undefined,
            statusTime: nanosToDate(child.statusTimeUnixNano),
        };
        return [component, ...flattenComponents(child.componentHealthMap, scope)];
    });
}

function stringAttributes(attrs: KeyValue[]): Record<string, string> {
    const out: Record<string, string> = {};
    for (const { key, value } of attrs) {
        if (value?.value.case === 'stringValue') out[key] = value.value.value;
    }
    return out;
}

export function toFleetCollector(view: CollectorView): FleetCollector {
    const desc = view.desc;
    const status = view.status;
    const attrs = {
        ...stringAttributes(desc?.nonIdentifyingAttributes ?? []),
        ...stringAttributes(desc?.identifyingAttributes ?? []),
    };
    const os = attrs['os.type'];
    const arch = attrs['host.arch'];
    return {
        id: desc?.id ?? '',
        instanceId: attrs['service.instance.id'],
        name: desc?.friendlyName || desc?.id || '',
        platform: os || arch ? { os, arch } : undefined,
        version: attrs['service.version'],
        labels: { ...desc?.attributes },
        connection: status?.connStatus?.state ?? CollectorState.UNKNOWN,
        sync: {
            status: status?.syncStatus?.status ?? ConfigSyncStatus.UNKNOWN,
            reason: status?.syncStatus?.configSyncReason || undefined,
        },
        healthy: status?.health?.healthy,
        lastError: status?.health?.lastError || undefined,
        components: flattenComponents(status?.health?.componentHealthMap),
        capabilities: [...(desc?.capabilities ?? [])],
    };
}

export const toneColor = (tone: StatusTone) => `var(--status-${tone})`;

export function collectorTone(c: FleetCollector): StatusTone {
    const connection = collectorStateTone(c.connection);
    if (connection === 'neutral') return 'neutral';
    if (connection === 'error' || c.healthy === false || c.sync.status === ConfigSyncStatus.ERROR) return 'error';
    if (c.components.some((comp) => comp.tone === 'error') || c.sync.status === ConfigSyncStatus.OUT_OF_SYNC) {
        return 'warn';
    }
    if (c.sync.status === ConfigSyncStatus.APPLYING) return 'info';
    return 'ok';
}

export function signalRollup(
    c: FleetCollector,
): Record<Signal, { healthy: number; total: number; tone: StatusTone }> {
    const rollup = {} as Record<Signal, { healthy: number; total: number; tone: StatusTone }>;
    for (const signal of SIGNALS) {
        const members = c.components.filter((comp) => comp.signal === signal);
        rollup[signal] = {
            healthy: members.filter((comp) => comp.tone === 'ok').length,
            total: members.length,
            tone: members.length ? worstTone(members.map((comp) => comp.tone)) : 'neutral',
        };
    }
    return rollup;
}

export function fleetRollup(cs: FleetCollector[]): Record<StatusTone, number> {
    const counts: Record<StatusTone, number> = { neutral: 0, ok: 0, warn: 0, info: 0, error: 0 };
    for (const c of cs) counts[collectorTone(c)]++;
    return counts;
}

export function componentRollup(
    c: FleetCollector,
): { counts: Record<StatusTone, number>; exceptions: FleetComponent[] } {
    const counts: Record<StatusTone, number> = { neutral: 0, ok: 0, warn: 0, info: 0, error: 0 };
    for (const comp of c.components) counts[comp.tone]++;
    const exceptions = c.components
        .filter((comp) => comp.tone !== 'ok')
        .sort((a, b) => toneRank(a.tone) - toneRank(b.tone));
    return { counts, exceptions };
}

export function sortExceptionsFirst(cs: FleetCollector[]): FleetCollector[] {
    return [...cs].sort(
        (a, b) => toneRank(collectorTone(a)) - toneRank(collectorTone(b)) || a.name.localeCompare(b.name),
    );
}

const CAPABILITY_GROUPS: { group: string; members: Record<string, string> }[] = [
    {
        group: 'Manage',
        members: {
            AcceptsRemoteConfig: 'Remote config',
            AcceptsRestartCommand: 'Restart',
            AcceptsPackages: 'Packages',
            AcceptsOpAMPConnectionSettings: 'OpAMP connection',
            AcceptsOtherConnectionSettings: 'Other connections',
        },
    },
    {
        group: 'Reports',
        members: {
            ReportsStatus: 'Status',
            ReportsHealth: 'Health',
            ReportsHeartbeat: 'Heartbeat',
            ReportsEffectiveConfig: 'Effective config',
            ReportsRemoteConfig: 'Applied config',
            ReportsAvailableComponents: 'Available components',
            ReportsPackageStatuses: 'Package statuses',
        },
    },
    {
        group: 'Own telemetry',
        members: { ReportsOwnTraces: 'Traces', ReportsOwnMetrics: 'Metrics', ReportsOwnLogs: 'Logs' },
    },
];

export function capabilityGroups(caps: string[]): { group: string; labels: string[] }[] {
    const have = new Set(caps);
    const known = new Set(CAPABILITY_GROUPS.flatMap((g) => Object.keys(g.members)));
    const groups = CAPABILITY_GROUPS.map(({ group, members }) => ({
        group,
        labels: Object.entries(members).filter(([name]) => have.has(name)).map(([, label]) => label),
    }));
    groups.push({ group: 'Other', labels: caps.filter((cap) => !known.has(cap)) });
    return groups.filter((g) => g.labels.length > 0);
}
