import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { Alert, Code, Stack, Text } from '@mantine/core';
import { Code as ConnectCode, ConnectError } from '@connectrpc/connect';
import { create } from '@bufbuild/protobuf';
import {
    ValidationService,
    ValidationStatusSchema,
    type Finding,
    type ValidationStatus,
} from '../gen/api/pkg/api/validation/v1alpha1/validation_pb';
import { useClient } from '../api';
import { PageHeader } from '../components/page/PageHeader';
import { Table } from '../components/Table';
import { ValidationStatusPanel } from './ValidationStatusPanel';
import { FindingsToolbar, type FindingsFilter } from './FindingsToolbar';
import { buildFindingColumns } from './findingColumns';
import { FindingContext } from './FindingCells';
import { findingKey, matchesSearch } from './findings';

const POLL_INTERVAL_MS = 15_000;

const ENABLE_SNIPPET = `validation:
  registry: https://github.com/open-telemetry/semantic-conventions.git@v1.40.0[model]
  sample_interval: 1m
  absent_after: 10m`;

export type ValidationState =
    | { kind: 'loading' }
    | { kind: 'disabled' }
    | { kind: 'ready'; status: ValidationStatus; findings: Finding[] };

export interface ValidationViewProps {
    state: ValidationState;
    error?: string;
    filter: FindingsFilter;
    onFilterChange: (filter: FindingsFilter) => void;
    onRefresh: () => void;
    refreshing?: boolean;
}

export function ValidationView({ state, error, filter, onFilterChange, onRefresh, refreshing }: ValidationViewProps) {
    const columns = useMemo(() => buildFindingColumns(), []);
    const findings = useMemo(
        () => (state.kind === 'ready' ? state.findings.filter((f) => matchesSearch(f, filter.search)) : []),
        [state, filter.search],
    );

    return (
        <Stack gap="md" style={{ flex: 1, minHeight: 0 }}>
            <PageHeader title="Validation" />
            {state.kind === 'disabled' && (
                <Alert color="gray" title="Validation is not enabled">
                    <Stack gap="xs">
                        <Text size="sm">Add a <Code>validation</Code> block to the otelfleet config:</Text>
                        <Code block>{ENABLE_SNIPPET}</Code>
                    </Stack>
                </Alert>
            )}
            {error && (
                <Alert color="red" title="Failed to load validation status">{error}</Alert>
            )}
            {state.kind === 'ready' && (
                <>
                    <ValidationStatusPanel status={state.status} />
                    <FindingsToolbar
                        filter={filter}
                        onFilterChange={onFilterChange}
                        onRefresh={onRefresh}
                        refreshing={refreshing}
                    />
                    <Table<Finding>
                        title={`Findings (${findings.length})`}
                        data={findings}
                        columns={columns}
                        rowKey={findingKey}
                        expandedContent={(row) => <FindingContext finding={row} />}
                    />
                </>
            )}
        </Stack>
    );
}

export function ValidationPage() {
    const client = useClient(ValidationService);
    const [state, setState] = useState<ValidationState>({ kind: 'loading' });
    const [filter, setFilter] = useState<FindingsFilter>({ levels: [], includeResolved: false, search: '' });
    const [error, setError] = useState<string>();
    const [refreshing, setRefreshing] = useState(false);
    const generation = useRef(0);

    const { levels, includeResolved } = filter;
    const load = useCallback(async () => {
        const gen = ++generation.current;
        setRefreshing(true);
        try {
            const [statusResp, findingsResp] = await Promise.all([
                client.getStatus({}),
                client.listFindings({ levels, includeResolved }),
            ]);
            if (gen !== generation.current) return;
            setState({
                kind: 'ready',
                status: statusResp.status ?? create(ValidationStatusSchema),
                findings: findingsResp.findings,
            });
            setError(undefined);
        } catch (e) {
            if (gen !== generation.current) return;
            const err = ConnectError.from(e);
            if (err.code === ConnectCode.Unimplemented || err.code === ConnectCode.NotFound) {
                setState({ kind: 'disabled' });
                setError(undefined);
            } else {
                setError(err.message);
            }
        } finally {
            if (gen === generation.current) setRefreshing(false);
        }
    }, [client, levels, includeResolved]);

    useEffect(() => {
        const gen = generation;
        load();
        const id = setInterval(load, POLL_INTERVAL_MS);
        return () => {
            clearInterval(id);
            gen.current++;
        };
    }, [load]);

    return (
        <ValidationView
            state={state}
            error={error}
            filter={filter}
            onFilterChange={setFilter}
            onRefresh={load}
            refreshing={refreshing}
        />
    );
}
