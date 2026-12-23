import { create } from '@bufbuild/protobuf';
import {
    CollectorState,
    CollectorViewSchema,
    ConfigSyncStatus,
} from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import type { CollectorView } from '../../gen/api/pkg/api/deployment/v1alpha1/deployment_pb';
import type { StatusTone } from '../StatusBadge';
import type { FleetCollector, FleetComponent, Signal } from './fleetModel';

const STATUS_TIME = new Date('2024-01-01T01:00:00Z');

const ALL_CAPABILITIES = [
    'AcceptsRemoteConfig',
    'ReportsEffectiveConfig',
    'ReportsRemoteConfig',
    'ReportsStatus',
    'ReportsHealth',
    'ReportsHeartbeat',
    'ReportsOwnTraces',
    'ReportsOwnMetrics',
    'ReportsOwnLogs',
    'AcceptsRestartCommand',
];

const OWN_TELEMETRY = ['ReportsOwnTraces', 'ReportsOwnMetrics', 'ReportsOwnLogs'];

const PIPELINES: Record<Signal, { receivers: string[]; processors: string[]; exporters: string[] }> = {
    traces: { receivers: ['otlp'], processors: ['memory_limiter', 'batch'], exporters: ['otlp'] },
    metrics: { receivers: ['otlp', 'prometheus'], processors: ['batch'], exporters: ['prometheusremotewrite'] },
    logs: { receivers: ['filelog'], processors: ['batch'], exporters: ['otlp'] },
};

const REGIONS = ['us-east', 'us-west', 'eu-central', 'ap-south'];
const ENVS = ['prod', 'staging'];

function mulberry32(seed: number): () => number {
    let a = seed >>> 0;
    return () => {
        a = (a + 0x6d2b79f5) >>> 0;
        let t = a;
        t = Math.imul(t ^ (t >>> 15), t | 1);
        t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
        return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
    };
}

function component(
    pipeline: string,
    kind: string,
    name: string,
    failing: ReadonlySet<string> = new Set(),
): FleetComponent {
    const id = `${pipeline}/${kind}/${name}`;
    const failed = failing.has(id);
    return {
        id,
        kind,
        name,
        pipeline,
        signal: pipeline as Signal,
        tone: failed ? 'error' : 'ok',
        status: failed ? 'StatusRecoverableError' : 'StatusOK',
        lastError: failed ? 'Exporting failed. Will retry the request after interval.' : undefined,
        statusTime: STATUS_TIME,
    };
}

function standardComponents(failing: ReadonlySet<string> = new Set()): FleetComponent[] {
    return (Object.keys(PIPELINES) as Signal[]).flatMap((signal) => {
        const { receivers, processors, exporters } = PIPELINES[signal];
        const pipeline: FleetComponent = {
            id: `pipeline/${signal}`,
            kind: 'pipeline',
            name: signal,
            pipeline: signal,
            signal,
            tone: 'ok',
            status: 'StatusOK',
            statusTime: STATUS_TIME,
        };
        return [
            pipeline,
            ...receivers.map((n) => component(signal, 'receiver', n, failing)),
            ...processors.map((n) => component(signal, 'processor', n, failing)),
            ...exporters.map((n) => component(signal, 'exporter', n, failing)),
        ];
    });
}

export function mockCollector(overrides: Partial<FleetCollector> = {}): FleetCollector {
    return {
        id: 'collector-01',
        instanceId: '7f3c9a20-1e4b-4c8a-9f2d-2a1b3c4d5e6f',
        name: 'web-collector-01',
        platform: { os: 'linux', arch: 'amd64' },
        version: '0.104.0',
        labels: { region: 'us-east', env: 'prod' },
        connection: CollectorState.CONNECTED,
        sync: { status: ConfigSyncStatus.IN_SYNC },
        healthy: true,
        components: standardComponents(),
        capabilities: ALL_CAPABILITIES,
        ...overrides,
    };
}

export const HEALTHY_COLLECTOR = mockCollector({ id: 'healthy', name: 'healthy-collector' });

export const DEGRADED_COLLECTOR = mockCollector({
    id: 'degraded',
    name: 'degraded-collector',
    components: standardComponents(new Set(['traces/exporter/otlp'])),
});

export const FAILED_COLLECTOR = mockCollector({
    id: 'failed',
    name: 'failed-collector',
    healthy: false,
    lastError: 'exporter "otlp": connection refused to https://otel.example.com:4317',
    sync: { status: ConfigSyncStatus.ERROR, reason: 'Failed to apply config: invalid exporter endpoint' },
    components: standardComponents(new Set(['traces/exporter/otlp', 'logs/exporter/otlp'])),
});

export const DISCONNECTED_COLLECTOR = mockCollector({
    id: 'disconnected',
    name: 'disconnected-collector',
    connection: CollectorState.DISCONNECTED,
    sync: { status: ConfigSyncStatus.UNKNOWN },
    healthy: undefined,
    components: [],
});

export const NO_HEALTH_COLLECTOR = mockCollector({
    id: 'no-health',
    name: 'no-health-collector',
    healthy: undefined,
    components: [],
    platform: undefined,
    version: undefined,
    instanceId: undefined,
});

export const NO_OWN_TELEMETRY_COLLECTOR = mockCollector({
    id: 'no-own-telemetry',
    name: 'no-own-telemetry-collector',
    capabilities: ALL_CAPABILITIES.filter((c) => !OWN_TELEMETRY.includes(c)),
});

const DEFAULT_DISTRIBUTION: Partial<Record<StatusTone, number>> = {
    ok: 85,
    warn: 8,
    error: 3,
    neutral: 3,
    info: 1,
};

function pick<T>(rng: () => number, items: T[]): T {
    return items[Math.floor(rng() * items.length)];
}

function pickTone(rng: () => number, distribution: Partial<Record<StatusTone, number>>): StatusTone {
    const entries = Object.entries(distribution) as [StatusTone, number][];
    const total = entries.reduce((sum, [, weight]) => sum + weight, 0);
    let roll = rng() * total;
    for (const [tone, weight] of entries) {
        roll -= weight;
        if (roll < 0) return tone;
    }
    return entries[entries.length - 1][0];
}

function toneOverrides(rng: () => number, tone: StatusTone): Partial<FleetCollector> {
    const exporters = (Object.keys(PIPELINES) as Signal[]).flatMap((s) =>
        PIPELINES[s].exporters.map((n) => `${s}/exporter/${n}`),
    );
    switch (tone) {
        case 'warn':
            return rng() < 0.5
                ? { components: standardComponents(new Set([pick(rng, exporters)])) }
                : { sync: { status: ConfigSyncStatus.OUT_OF_SYNC, reason: 'Assigned config newer than reported hash' } };
        case 'error':
            if (rng() < 0.3) {
                return {
                    connection: CollectorState.DISCONNECTED,
                    sync: { status: ConfigSyncStatus.UNKNOWN },
                    healthy: undefined,
                    components: [],
                };
            }
            return {
                healthy: false,
                lastError: 'exporter failed: connection refused',
                components: standardComponents(new Set([pick(rng, exporters)])),
            };
        case 'neutral':
            return {
                connection: CollectorState.UNKNOWN,
                sync: { status: ConfigSyncStatus.UNKNOWN },
                healthy: undefined,
                components: [],
            };
        case 'info':
            return { sync: { status: ConfigSyncStatus.APPLYING } };
        default:
            return {};
    }
}

export function mockFleet({
    seed,
    count,
    distribution = DEFAULT_DISTRIBUTION,
}: {
    seed: number;
    count: number;
    distribution?: Partial<Record<StatusTone, number>>;
}): FleetCollector[] {
    const rng = mulberry32(seed);
    return Array.from({ length: count }, (_, i) => {
        const tone = pickTone(rng, distribution);
        const n = String(i + 1).padStart(4, '0');
        return mockCollector({
            id: `collector-${n}`,
            name: `collector-${n}`,
            version: pick(rng, ['0.104.0', '0.105.0', '0.106.1']),
            labels: { region: pick(rng, REGIONS), env: pick(rng, ENVS) },
            ...toneOverrides(rng, tone),
        });
    });
}

function toHealth(components: FleetComponent[]) {
    const entry = (c: FleetComponent) => ({
        healthy: c.tone !== 'error',
        status: c.status,
        lastError: c.lastError ?? '',
        statusTimeUnixNano: c.statusTime ? BigInt(c.statusTime.getTime()) * 1_000_000n : 0n,
    });
    const map: { [key: string]: ReturnType<typeof entry> & { componentHealthMap?: { [key: string]: ReturnType<typeof entry> } } } = {};
    for (const c of components.filter((x) => x.kind === 'pipeline')) {
        map[`pipeline:${c.name}`] = { ...entry(c), componentHealthMap: {} };
    }
    for (const c of components.filter((x) => x.kind !== 'pipeline')) {
        const parent = c.pipeline ? map[`pipeline:${c.pipeline}`] : undefined;
        (parent?.componentHealthMap ?? map)[`${c.kind}:${c.name}`] = entry(c);
    }
    return map;
}

const strAttr = (key: string, value: string) => ({
    key,
    value: { value: { case: 'stringValue' as const, value } },
});

export function mockCollectorView(overrides: Partial<FleetCollector> = {}): CollectorView {
    const c = mockCollector(overrides);
    return create(CollectorViewSchema, {
        desc: {
            id: c.id,
            friendlyName: c.name,
            identifyingAttributes: [
                ...(c.instanceId ? [strAttr('service.instance.id', c.instanceId)] : []),
                ...(c.version ? [strAttr('service.version', c.version)] : []),
            ],
            nonIdentifyingAttributes: [
                ...(c.platform?.os ? [strAttr('os.type', c.platform.os)] : []),
                ...(c.platform?.arch ? [strAttr('host.arch', c.platform.arch)] : []),
            ],
            attributes: c.labels,
            capabilities: c.capabilities,
        },
        status: {
            connStatus: { state: c.connection },
            syncStatus: { status: c.sync.status, configSyncReason: c.sync.reason ?? '' },
            health: c.healthy === undefined
                ? undefined
                : {
                    healthy: c.healthy,
                    lastError: c.lastError ?? '',
                    componentHealthMap: toHealth(c.components),
                },
        },
    });
}
