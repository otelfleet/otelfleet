import { useMemo } from 'react';
import { Alert, Box, Center, Code, Loader } from '@mantine/core';
import { ExclamationTriangleIcon, InfoCircledIcon } from '@radix-ui/react-icons';
import { apiBaseUrl } from '../api/auth';
import { PageHeader } from '../components/page/PageHeader';
import { victoriaLogsDatasource } from '../observability/datasource';
import { LogsDashboard } from '../observability/LogsDashboard';
import { ObservabilityProvider } from '../observability/ObservabilityProvider';
import { useBackendAvailable, type BackendProbe, type BackendStatus } from '../observability/useBackendAvailable';

const defaultVictoriaLogsUrl = new URL('/victorialogs', apiBaseUrl).toString();

export interface LogsPageProps {
  victoriaLogsUrl?: string;
  probe?: BackendProbe;
}

export function LogsPage({ victoriaLogsUrl = defaultVictoriaLogsUrl, probe }: LogsPageProps) {
  const status = useBackendAvailable(`${victoriaLogsUrl}/-/healthy`, probe);
  const datasources = useMemo(() => [victoriaLogsDatasource(victoriaLogsUrl)], [victoriaLogsUrl]);
  return (
    <Box style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <PageHeader title="Logs" />
      {status === 'available'
        ? (
          <ObservabilityProvider datasources={datasources}>
            <Box style={{ flex: 1, minHeight: 0 }}>
              <LogsDashboard />
            </Box>
          </ObservabilityProvider>
        )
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
