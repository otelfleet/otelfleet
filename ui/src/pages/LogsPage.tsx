import { useMemo } from 'react';
import { Alert, Box, Center, Code, Loader } from '@mantine/core';
import { ExclamationTriangleIcon, InfoCircledIcon } from '@radix-ui/react-icons';
import type { LogsMountOptions, MountFn } from '../../metrics/src/contract';
import { apiBaseUrl } from '../api/auth';
import { PageHeader } from '../components/page/PageHeader';
import { IslandHost } from '../metrics/IslandHost';
import { loadIsland } from '../metrics/loadIsland';
import { useBackendAvailable, type BackendProbe, type BackendStatus } from '../metrics/useBackendAvailable';

const defaultVictoriaLogsUrl = new URL('/victorialogs', apiBaseUrl).toString();
const loadLogsIsland = () => loadIsland('logs');

export interface LogsPageProps {
  victoriaLogsUrl?: string;
  probe?: BackendProbe;
  load?: () => Promise<MountFn<LogsMountOptions>>;
}

export function LogsPage({ victoriaLogsUrl = defaultVictoriaLogsUrl, probe, load = loadLogsIsland }: LogsPageProps) {
  const status = useBackendAvailable(`${victoriaLogsUrl}/-/healthy`, probe);
  const options = useMemo(() => ({ victoriaLogsUrl }), [victoriaLogsUrl]);
  return (
    <Box style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <PageHeader title="Logs" />
      {status === 'available'
        ? <IslandHost load={load} options={options} errorTitle="Could not load logs" />
        : <LogsStatus status={status} />}
    </Box>
  );
}

function LogsStatus({ status }: { status: Exclude<BackendStatus, 'available'> }) {
  return (
    <Center style={{ flex: 1 }}>
      {status === 'checking' && <Loader />}
      {status === 'disabled' && (
        <Alert color="gray" title="Logs storage disabled" icon={<InfoCircledIcon />}>
          Enable <Code>storage.embedded.logs</Code> in the server storage config to query logs.
        </Alert>
      )}
      {status === 'error' && (
        <Alert color="red" title="Logs storage unavailable" icon={<ExclamationTriangleIcon />} />
      )}
    </Center>
  );
}
