import { useMemo, useState } from 'react';
import { Box, Stack } from '@mui/material';
import { DataQueriesProvider, TimeRangeControls } from '@perses-dev/plugin-system';
import { Panel } from '@perses-dev/dashboards';
import type { PanelDefinition, QueryDefinition } from '@perses-dev/spec';
import type { LogsTableOptions } from '@perses-dev/logs-table-plugin';
import type { TimeSeriesChartOptions } from '@perses-dev/timeseries-chart-plugin';
import { LogsQueryBar } from './LogsQueryBar';

const DEFAULT_QUERY = '*';
const HITS_HEIGHT = 160;

const panelOptions = { hideHeader: true };
const tableOptions = { showTime: true, enableDetails: true, allowWrap: false } satisfies LogsTableOptions;
const hitsOptions = { visual: { display: 'bar' } } satisfies TimeSeriesChartOptions;

export function LogsDashboard() {
  const [draft, setDraft] = useState(DEFAULT_QUERY);
  const [committed, setCommitted] = useState(DEFAULT_QUERY);
  const [timeZone, setTimeZone] = useState('local');

  const logQueries = useMemo(() => [toLogQueryDefinition(committed)], [committed]);
  const hitsQueries = useMemo(() => [toHitsQueryDefinition(committed)], [committed]);
  const logsPanel = useMemo(() => toLogsPanel(logQueries), [logQueries]);
  const hitsPanel = useMemo(() => toHitsPanel(hitsQueries), [hitsQueries]);

  return (
    <Stack spacing={2} sx={{ height: '100%', minHeight: 0 }}>
      <Stack direction="row" justifyContent="flex-end">
        <TimeRangeControls timeZone={timeZone} onTimeZoneChange={(tz) => setTimeZone(tz.value)} />
      </Stack>
      <LogsQueryBar draft={draft} onDraftChange={setDraft} onRun={() => setCommitted(draft)} />
      <Box sx={{ height: HITS_HEIGHT, flexShrink: 0 }}>
        <DataQueriesProvider definitions={hitsQueries}>
          <Panel definition={hitsPanel} panelOptions={panelOptions} sx={{ height: '100%' }} />
        </DataQueriesProvider>
      </Box>
      <DataQueriesProvider definitions={logQueries}>
        <Box sx={{ flex: 1, minHeight: 0 }}>
          <Panel definition={logsPanel} panelOptions={panelOptions} sx={{ height: '100%' }} />
        </Box>
      </DataQueriesProvider>
    </Stack>
  );
}

function toLogQueryDefinition(query: string): QueryDefinition {
  return {
    kind: 'LogQuery',
    spec: { plugin: { kind: 'VictoriaLogsLogQuery', spec: { query } } },
  };
}

function toHitsQueryDefinition(query: string): QueryDefinition {
  return {
    kind: 'TimeSeriesQuery',
    spec: { plugin: { kind: 'VictoriaLogsTimeSeriesQuery', spec: { query: `${query} | stats count() hits` } } },
  };
}

function toLogsPanel(queries: QueryDefinition[]): PanelDefinition {
  return {
    kind: 'Panel',
    spec: { plugin: { kind: 'LogsTable', spec: tableOptions }, queries },
  };
}

function toHitsPanel(queries: QueryDefinition[]): PanelDefinition {
  return {
    kind: 'Panel',
    spec: { plugin: { kind: 'TimeSeriesChart', spec: hitsOptions }, queries },
  };
}
