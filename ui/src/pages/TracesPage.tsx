import { useMemo } from 'react';
import { Alert, Box, Center, Code, Loader } from '@mantine/core';
import { ExclamationTriangleIcon, InfoCircledIcon } from '@radix-ui/react-icons';
import type { TracesMountOptions, MountFn } from '../../metrics/src/contract';
import { apiBaseUrl } from '../api/auth';
import { PageHeader } from '../components/page/PageHeader';
import { IslandHost } from '../metrics/IslandHost';
import { loadIsland } from '../metrics/loadIsland';
import { useBackendAvailable, type BackendProbe, type BackendStatus } from '../metrics/useBackendAvailable';

const defaultVictoriaTracesUrl = new URL('/victoriatraces', apiBaseUrl).toString();
const loadTracesIsland = () => loadIsland('traces');

export interface TracesPageProps {
  victoriaTracesUrl?: string;
  probe?: BackendProbe;
  load?: () => Promise<MountFn<TracesMountOptions>>;
}

export function TracesPage({ victoriaTracesUrl = defaultVictoriaTracesUrl, probe, load = loadTracesIsland }: TracesPageProps) {
  const status = useBackendAvailable(`${victoriaTracesUrl}/-/healthy`, probe);
  const options = useMemo(() => ({ victoriaTracesUrl }), [victoriaTracesUrl]);
  return (
    <Box style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <PageHeader title="Traces" />
      {status === 'available'
        ? <IslandHost load={load} options={options} errorTitle="Could not load traces" />
        : <TracesStatus status={status} />}
    </Box>
  );
}

function TracesStatus({ status }: { status: Exclude<BackendStatus, 'available'> }) {
  return (
    <Center style={{ flex: 1 }}>
      {status === 'checking' && <Loader />}
      {status === 'disabled' && (
        <Alert color="gray" title="Traces storage disabled" icon={<InfoCircledIcon />}>
          Enable <Code>storage.embedded.traces</Code> in the server storage config to query traces.
        </Alert>
      )}
      {status === 'error' && (
        <Alert color="red" title="Traces storage unavailable" icon={<ExclamationTriangleIcon />} />
      )}
    </Center>
  );
}
