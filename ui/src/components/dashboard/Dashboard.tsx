import { useMemo, useState } from 'react';
import { Box, Stack } from '@mui/material';
import { Panel } from '@perses-dev/dashboards';
import type { FormatOptions } from '@perses-dev/components';
import type { PanelDefinition, QueryDefinition } from '@perses-dev/spec';
import { DataQueriesProvider, TimeRangeControls } from '@perses-dev/plugin-system';
import type { PrometheusTimeSeriesQuerySpec } from '@perses-dev/prometheus-plugin';
import type { TimeSeriesChartOptions } from '@perses-dev/timeseries-chart-plugin';

export type Unit =
  | 'decimal'
  | 'percent'
  | 'percent-decimal'
  | 'seconds'
  | 'milliseconds'
  | 'bytes'
  | 'bytes/sec'
  | 'counts/sec'
  | 'events/sec'
  | 'ops/sec'
  | 'requests/sec';

export type Step = `${number}${'s' | 'm' | 'h'}`;

export interface PromQuery {
  expr: string;
  /** Series name template, e.g. `{{service_name}} {{instance}}`. */
  legend?: string;
  minStep?: Step;
}

export interface Threshold {
  value: number;
  color?: string;
}

interface GraphBase {
  title?: string;
  queries: Array<string | PromQuery>;
}

export interface TimeSeriesGraph extends GraphBase {
  type: 'timeseries';
  unit?: Unit;
  display?: 'line' | 'bar';
  stacked?: boolean;
  min?: number;
  max?: number;
  legend?: 'bottom' | 'right' | 'hidden';
  thresholds?: Threshold[];
}

export type GraphDefinition = TimeSeriesGraph;

/** Must render under ObservabilityProvider. Define `graph` outside render or memoize it. */
export function Dashboard({ graph }: { graph: GraphDefinition }) {
  const [timezone, setTimeZone] = useState('local');
  const { panel, queries } = useMemo(() => toPerses(graph), [graph]);
  const panelOptions = useMemo(() => ({ hideHeader: !graph.title }), [graph.title]);

  return (
    <Stack spacing={2} sx={{ height: '100%', minHeight: 0 }}>
      <Stack direction="row" justifyContent="flex-end">
        <TimeRangeControls timeZone={timezone} onTimeZoneChange={(tz) => setTimeZone(tz.value)} />
      </Stack>
      <Box sx={{ flex: 1, minHeight: 0 }}>
        <DataQueriesProvider definitions={queries}>
          <Panel definition={panel} panelOptions={panelOptions} sx={{ height: '100%' }} />
        </DataQueriesProvider>
      </Box>
    </Stack>
  );
}

function toPerses(graph: GraphDefinition): { panel: PanelDefinition; queries: QueryDefinition[] } {
  const queries = graph.queries.map(toQueryDefinition);
  const panel: PanelDefinition = {
    kind: 'Panel',
    spec: {
      display: { name: graph.title ?? '' },
      plugin: toPlugin(graph),
      queries,
    },
  };
  return { panel, queries };
}

function toPlugin(graph: GraphDefinition): PanelDefinition['spec']['plugin'] {
  switch (graph.type) {
    case 'timeseries':
      return { kind: 'TimeSeriesChart', spec: timeSeriesOptions(graph) };
  }
}

function timeSeriesOptions(graph: TimeSeriesGraph) {
  return {
    legend: graph.legend === 'hidden' ? undefined : { position: graph.legend ?? 'bottom' },
    yAxis: { format: graph.unit && formatFor(graph.unit), min: graph.min, max: graph.max },
    visual: { display: graph.display, stack: graph.stacked ? 'all' : undefined },
    thresholds: graph.thresholds && { steps: graph.thresholds },
  } satisfies TimeSeriesChartOptions;
}

function toQueryDefinition(query: string | PromQuery): QueryDefinition {
  const { expr, legend, minStep }: PromQuery = typeof query === 'string' ? { expr: query } : query;
  const spec = { query: expr, seriesNameFormat: legend, minStep } satisfies PrometheusTimeSeriesQuerySpec;
  return {
    kind: 'TimeSeriesQuery',
    spec: { plugin: { kind: 'PrometheusTimeSeriesQuery', spec } },
  };
}

function formatFor(unit: Unit): FormatOptions {
  return { unit };
}
