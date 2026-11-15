import type { KeyboardEvent } from 'react';
import { Box, Button, Stack } from '@mui/material';
import { useDatasourceClient } from '@perses-dev/plugin-system';
import { LimitSelect, TraceQLEditor, type TempoClient } from '@perses-dev/tempo-plugin';
import { TEMPO_DATASOURCE_KIND } from './datasource';

const tempoSelector = { kind: TEMPO_DATASOURCE_KIND };

export interface TracesQueryBarProps {
  query: string;
  limit: number;
  onQueryChange: (query: string) => void;
  onLimitChange: (limit: number) => void;
  onRun: () => void;
}

export function TracesQueryBar({ query, limit, onQueryChange, onLimitChange, onRun }: TracesQueryBarProps) {
  const { data: client } = useDatasourceClient<TempoClient>(tempoSelector);
  const runOnShiftEnter = (event: KeyboardEvent) => {
    if (event.key === 'Enter' && event.shiftKey) {
      event.preventDefault();
      onRun();
    }
  };

  return (
    <Stack direction="row" spacing={1} alignItems="flex-start">
      <Box flex={1} minWidth={0} onKeyDownCapture={runOnShiftEnter}>
        <TraceQLEditor client={client} value={query} onChange={onQueryChange} />
      </Box>
      <LimitSelect value={limit} setValue={onLimitChange} />
      <Button variant="contained" onClick={onRun}>Run</Button>
    </Stack>
  );
}
