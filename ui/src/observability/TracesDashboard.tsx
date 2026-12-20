import { useMemo, useState } from 'react';
import { Box, Button, Stack, Typography } from '@mui/material';
import { DataQueriesProvider, TimeRangeControls } from '@perses-dev/plugin-system';
import { Panel } from '@perses-dev/dashboards';
import { isValidTraceId, type PanelDefinition, type QueryDefinition } from '@perses-dev/spec';
import { DEFAULT_SEARCH_LIMIT, type TempoTraceQuerySpec } from '@perses-dev/tempo-plugin';
import type { ScatterChartOptions } from '@perses-dev/scatter-chart-plugin';
import type { TraceTableOptions } from '@perses-dev/trace-table-plugin';
import type { TracingGanttChartOptions } from '@perses-dev/tracing-gantt-chart-plugin';
import { spanLink, traceLink, type TraceSelection } from './traceLinks';
import { TraceRouterProvider } from './TraceRouterProvider';
import { TracesQueryBar } from './TracesQueryBar';

const DEFAULT_SPEC: TempoTraceQuerySpec = { query: '{}', limit: DEFAULT_SEARCH_LIMIT };

const panelOptions = { hideHeader: true };

export function TracesDashboard() {
  const [draft, setDraft] = useState(DEFAULT_SPEC);
  const [committed, setCommitted] = useState(DEFAULT_SPEC);
  const [selection, setSelection] = useState<TraceSelection>();
  const [timeZone, setTimeZone] = useState('local');

  const run = () => {
    setCommitted(draft);
    setSelection(undefined);
  };

  return (
    <TraceRouterProvider onSelect={setSelection}>
      <Stack spacing={2} sx={{ height: '100%', minHeight: 0 }}>
        <Stack direction="row" justifyContent="flex-end">
          <TimeRangeControls timeZone={timeZone} onTimeZoneChange={(tz) => setTimeZone(tz.value)} />
        </Stack>
        <TracesQueryBar
          query={draft.query}
          limit={draft.limit ?? DEFAULT_SEARCH_LIMIT}
          onQueryChange={(query) => setDraft((d) => ({ ...d, query }))}
          onLimitChange={(limit) => setDraft((d) => ({ ...d, limit }))}
          onRun={run}
        />
        {showsSingleTrace(committed, selection) ? (
          <TraceView
            selection={selection ?? { traceId: committed.query }}
            onBack={selection && !isValidTraceId(committed.query) ? () => setSelection(undefined) : undefined}
          />
        ) : (
          <SearchView spec={committed} />
        )}
      </Stack>
    </TraceRouterProvider>
  );
}

function SearchView({ spec }: { spec: TempoTraceQuerySpec }) {
  const queries = useMemo(() => [toTraceQueryDefinition(spec)], [spec]);
  const scatterPanel = useMemo(() => toScatterPanel(queries), [queries]);
  const tablePanel = useMemo(() => toTraceTablePanel(queries), [queries]);

  return (
    <DataQueriesProvider definitions={queries}>
      <Box sx={{ height: '35%', flexShrink: 0 }}>
        <Panel definition={scatterPanel} panelOptions={panelOptions} sx={{ height: '100%' }} />
      </Box>
      <Box sx={{ flex: 1, minHeight: 0 }}>
        <Panel definition={tablePanel} panelOptions={panelOptions} sx={{ height: '100%' }} />
      </Box>
    </DataQueriesProvider>
  );
}

interface TraceViewProps {
  selection: TraceSelection;
  onBack?: () => void;
}

function TraceView({ selection, onBack }: TraceViewProps) {
  const queries = useMemo(() => [toTraceQueryDefinition({ query: selection.traceId })], [selection.traceId]);
  const ganttPanel = useMemo(() => toGanttPanel(queries, selection.spanId), [queries, selection.spanId]);

  return (
    <DataQueriesProvider definitions={queries}>
      <Stack direction="row" spacing={2} alignItems="center">
        {onBack && <Button onClick={onBack}>Back to results</Button>}
        <Typography variant="body2" color="text.secondary" sx={{ fontFamily: 'monospace' }}>
          Trace {selection.traceId}
        </Typography>
      </Stack>
      <Box sx={{ flex: 1, minHeight: 0 }}>
        <Panel definition={ganttPanel} panelOptions={panelOptions} sx={{ height: '100%' }} />
      </Box>
    </DataQueriesProvider>
  );
}

function showsSingleTrace(committed: TempoTraceQuerySpec, selection: TraceSelection | undefined): boolean {
  return selection !== undefined || isValidTraceId(committed.query);
}

function toTraceQueryDefinition(spec: TempoTraceQuerySpec): QueryDefinition {
  return {
    kind: 'TraceQuery',
    spec: { plugin: { kind: 'TempoTraceQuery', spec: { ...spec } } },
  };
}

function toScatterPanel(queries: QueryDefinition[]): PanelDefinition {
  return {
    kind: 'Panel',
    spec: { plugin: { kind: 'ScatterChart', spec: { link: traceLink } satisfies ScatterChartOptions }, queries },
  };
}

function toTraceTablePanel(queries: QueryDefinition[]): PanelDefinition {
  return {
    kind: 'Panel',
    spec: { plugin: { kind: 'TraceTable', spec: { links: { trace: traceLink } } satisfies TraceTableOptions }, queries },
  };
}

function toGanttPanel(queries: QueryDefinition[], selectedSpanId: string | undefined): PanelDefinition {
  const options = { links: { trace: traceLink, span: spanLink }, selectedSpanId } satisfies TracingGanttChartOptions;
  return {
    kind: 'Panel',
    spec: { plugin: { kind: 'TracingGanttChart', spec: options }, queries },
  };
}
