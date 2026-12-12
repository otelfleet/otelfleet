import { useMemo } from 'react';
import { Alert, Box, Center, Code, Loader } from '@mantine/core';
import { ExclamationTriangleIcon, InfoCircledIcon } from '@radix-ui/react-icons';
import { apiBaseUrl } from '../api/auth';
import { PageHeader } from '../components/page/PageHeader';
import { tempoDatasource } from '../observability/datasource';
import { TracesDashboard } from '../observability/TracesDashboard';
import { ObservabilityProvider } from '../observability/ObservabilityProvider';
import { useBackendAvailable, type BackendProbe, type BackendStatus } from '../observability/useBackendAvailable';

const defaultVictoriaTracesUrl = new URL('/victoriatraces', apiBaseUrl).toString();

export interface TracesPageProps {
  victoriaTracesUrl?: string;
  probe?: BackendProbe;
}

export function TracesPage({ victoriaTracesUrl = defaultVictoriaTracesUrl, probe }: TracesPageProps) {
  const status = useBackendAvailable(`${victoriaTracesUrl}/-/healthy`, probe);
  const datasources = useMemo(() => [tempoDatasource(victoriaTracesUrl)], [victoriaTracesUrl]);
  return (
    <Box style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <PageHeader title="Traces" />
      {status === 'available'
        ? (
          <ObservabilityProvider datasources={datasources}>
            <Box style={{ flex: 1, minHeight: 0 }}>
              <TracesDashboard />
            </Box>
          </ObservabilityProvider>
        )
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
