import { useMemo, useState } from 'react';
import { Box, Stack } from '@mui/material';
import { DataQueriesProvider, TimeRangeControls } from '@perses-dev/plugin-system';
import { Panel } from '@perses-dev/dashboards';
import type { PanelDefinition, QueryDefinition } from '@perses-dev/spec';
import { QueryList } from './QueryList';

const panelOptions = { hideHeader: true };

export function MetricsDashboard({ prometheusUrl }: { prometheusUrl: string }) {
  const [drafts, setDrafts] = useState<string[]>(['']);
  const [committed, setCommitted] = useState<string[]>([]);
  const [timeZone, setTimeZone] = useState('local');

  const definitions = useMemo(() => committed.map(toQueryDefinition), [committed]);
  const panel = useMemo(() => toPanelDefinition(definitions), [definitions]);

  return (
    <Stack spacing={2} sx={{ height: '100%', minHeight: 0 }}>
      <Stack direction="row" justifyContent="flex-end">
        <TimeRangeControls timeZone={timeZone} onTimeZoneChange={(tz) => setTimeZone(tz.value)} />
      </Stack>
      <QueryList
        prometheusUrl={prometheusUrl}
        drafts={drafts}
        onDraftsChange={setDrafts}
        onRun={() => setCommitted(drafts.filter(isNonEmptyQuery))}
      />
      <Box sx={{ flex: 1, minHeight: 0 }}>
        <DataQueriesProvider definitions={definitions}>
          <Panel definition={panel} panelOptions={panelOptions} sx={{ height: '100%' }} />
        </DataQueriesProvider>
      </Box>
    </Stack>
  );
}

function toQueryDefinition(query: string): QueryDefinition {
  return {
    kind: 'TimeSeriesQuery',
    spec: { plugin: { kind: 'PrometheusTimeSeriesQuery', spec: { query } } },
  };
}

function toPanelDefinition(queries: QueryDefinition[]): PanelDefinition {
  return {
    kind: 'Panel',
    spec: {
      plugin: { kind: 'TimeSeriesChart', spec: {} },
      queries,
    },
  };
}

function isNonEmptyQuery(query: string): boolean {
  return query.trim() !== '';
}
