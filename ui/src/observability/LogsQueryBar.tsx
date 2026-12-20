import type { KeyboardEvent } from 'react';
import { Box, Button, Stack } from '@mui/material';
import { LogsQLEditor } from '@perses-dev/victorialogs-plugin/lib/components';

export interface LogsQueryBarProps {
  draft: string;
  onDraftChange: (query: string) => void;
  onRun: () => void;
}

export function LogsQueryBar({ draft, onDraftChange, onRun }: LogsQueryBarProps) {
  const runOnShiftEnter = (event: KeyboardEvent) => {
    if (event.key === 'Enter' && event.shiftKey) {
      event.preventDefault();
      onRun();
    }
  };

  return (
    <Stack direction="row" spacing={1} alignItems="flex-start">
      <Box flex={1} minWidth={0} onKeyDownCapture={runOnShiftEnter}>
        <LogsQLEditor value={draft} onChange={onDraftChange} />
      </Box>
      <Button variant="contained" onClick={onRun}>Run</Button>
    </Stack>
  );
}
