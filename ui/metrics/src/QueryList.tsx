import { useMemo, type KeyboardEvent } from 'react';
import { Box, Button, IconButton, Stack } from '@mui/material';
import { useFetch, type FetchFn } from '@perses-dev/client';
import { PromQLEditor, type PromQLEditorProps } from '@perses-dev/prometheus-plugin';
import { DATASOURCE_NAME, PROMETHEUS_DATASOURCE_KIND } from './datasource';

const datasource = { kind: PROMETHEUS_DATASOURCE_KIND, name: DATASOURCE_NAME } as const;

export interface QueryListProps {
  prometheusUrl: string;
  drafts: string[];
  onDraftsChange: (drafts: string[]) => void;
  onRun: () => void;
}

export function QueryList({ prometheusUrl, drafts, onDraftsChange, onRun }: QueryListProps) {
  const { fetch } = useFetch();
  const completeConfig = useCompleteConfig(prometheusUrl, fetch);

  const setDraft = (index: number, value: string) => onDraftsChange(drafts.map((d, i) => (i === index ? value : d)));
  const removeDraft = (index: number) => onDraftsChange(drafts.filter((_, i) => i !== index));
  const runOnShiftEnter = (event: KeyboardEvent) => {
    if (event.key === 'Enter' && event.shiftKey) {
      event.preventDefault();
      onRun();
    }
  };

  return (
    <Stack spacing={2}>
      {drafts.map((draft, index) => (
        <Stack key={index} direction="row" spacing={1} alignItems="flex-start">
          <Box flex={1} minWidth={0} onKeyDownCapture={runOnShiftEnter}>
            <PromQLEditor
              completeConfig={completeConfig}
              datasource={datasource}
              value={draft}
              onChange={(value) => setDraft(index, value)}
            />
          </Box>
          <IconButton aria-label="Remove query" onClick={() => removeDraft(index)} disabled={drafts.length === 1}>
            ×
          </IconButton>
        </Stack>
      ))}
      <Stack direction="row" spacing={1}>
        <Button variant="outlined" onClick={() => onDraftsChange([...drafts, ''])}>Add query</Button>
        <Button variant="contained" onClick={onRun}>Run</Button>
      </Stack>
    </Stack>
  );
}

function useCompleteConfig(prometheusUrl: string, fetchFn: FetchFn): PromQLEditorProps['completeConfig'] {
  return useMemo(() => ({ remote: { url: prometheusUrl, fetchFn, httpMethod: 'GET' } }), [prometheusUrl, fetchFn]);
}
