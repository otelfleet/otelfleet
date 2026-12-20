import { create, type MessageInitShape } from '@bufbuild/protobuf';
import { timestampFromDate } from '@bufbuild/protobuf/wkt';
import {
    CheckerState,
    FindingSchema,
    ValidationStatusSchema,
    type Finding,
    type ValidationStatus,
} from '../gen/api/pkg/api/validation/v1alpha1/validation_pb';

const minutesAgo = (m: number) => timestampFromDate(new Date(Date.now() - m * 60_000));

export const mockStatus = (overrides: MessageInitShape<typeof ValidationStatusSchema> = {}): ValidationStatus =>
    create(ValidationStatusSchema, {
        state: CheckerState.RUNNING,
        weaverVersion: '0.18.0',
        registry: 'https://github.com/open-telemetry/semantic-conventions.git@v1.40.0[model]',
        lastChecked: minutesAgo(0.5),
        ...overrides,
    });

const mockFinding = (overrides: MessageInitShape<typeof FindingSchema>): Finding =>
    create(FindingSchema, {
        serviceName: 'otelcol-contrib',
        serviceInstanceId: '01J9Z6K3R8Q2M4X7B5N1T0VWYC',
        signalType: 'metric',
        level: 'violation',
        origin: 'weaver',
        count: 1n,
        firstSeen: minutesAgo(42),
        lastSeen: minutesAgo(1),
        ...overrides,
    });

export const MOCK_FINDINGS: Finding[] = [
    mockFinding({
        agentId: '01J9Z6K3R8Q2M4X7B5N1T0VWYC',
        signalName: 'http.server.request.duration',
        id: 'unit_mismatch',
        sampleType: 'histogram',
        message: "Unit should be 's', but found 'ms'.",
        count: 37n,
    }),
    mockFinding({
        signalName: 'otelcol_exporter_sent_spans',
        id: 'missing_metric',
        sampleType: 'sum',
        message: "Metric 'otelcol_exporter_sent_spans' does not exist in the registry.",
        count: 120n,
    }),
    mockFinding({
        serviceName: 'checkout',
        serviceInstanceId: 'checkout-7d9f8c-x2l4q',
        signalName: 'http.client.request.duration',
        id: 'missing_attribute',
        sampleType: 'histogram',
        level: 'improvement',
        message: "Attribute 'server.address' is required but missing.",
        context: { attribute_key: 'server.address' },
        count: 4n,
    }),
    mockFinding({
        serviceName: 'checkout',
        serviceInstanceId: 'checkout-7d9f8c-x2l4q',
        signalName: 'db.client.operation.duration',
        id: 'metric_absent',
        origin: 'otelfleet',
        message: 'metric db.client.operation.duration not received from checkout for 12m0s',
    }),
    mockFinding({
        serviceName: 'checkout',
        serviceInstanceId: 'checkout-7d9f8c-x2l4q',
        signalName: 'http.client.request.duration',
        id: 'deprecated',
        level: 'information',
        message: "Attribute 'net.peer.name' is deprecated; use 'server.address'.",
        context: { attribute_key: 'net.peer.name' },
        lastSeen: minutesAgo(35),
        resolved: true,
    }),
];
