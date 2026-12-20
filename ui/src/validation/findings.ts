import type { Finding } from '../gen/api/pkg/api/validation/v1alpha1/validation_pb';
import type { StatusTone } from '../components/StatusBadge';

export type FindingLevel = 'violation' | 'improvement' | 'information';

export const FINDING_LEVELS: { value: FindingLevel; label: string; tone: StatusTone }[] = [
    { value: 'violation', label: 'Violation', tone: 'error' },
    { value: 'improvement', label: 'Improvement', tone: 'warn' },
    { value: 'information', label: 'Information', tone: 'info' },
];

export function levelDisplay(level: string): { label: string; tone: StatusTone } {
    return FINDING_LEVELS.find((l) => l.value === level) ?? { label: level || 'Unknown', tone: 'neutral' };
}

export function findingKey(f: Finding): string {
    return [f.serviceName, f.serviceInstanceId, f.signalName, f.id, f.sampleType, f.context['attribute_key'] ?? ''].join('\u0000');
}

export function matchesSearch(f: Finding, query: string): boolean {
    const q = query.trim().toLowerCase();
    if (!q) return true;
    return [f.signalName, f.id, f.serviceName, f.serviceInstanceId, f.message]
        .some((field) => field.toLowerCase().includes(q));
}
