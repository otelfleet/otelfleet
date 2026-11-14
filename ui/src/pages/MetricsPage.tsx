import { Alert, Box, Center, Loader } from '@mantine/core';
import { ExclamationTriangleIcon, InfoCircledIcon } from '@radix-ui/react-icons';
import type { MountFn } from '../../metrics/src/contract';
import { apiBaseUrl } from '../api/auth';
import { PageHeader } from '../components/page/PageHeader';
import { MetricsIslandHost } from '../metrics/MetricsIslandHost';
import { useTsdbAvailable, type TsdbProbe, type TsdbStatus } from '../metrics/useTsdbAvailable';

const defaultPrometheusUrl = new URL('/prometheus', apiBaseUrl).toString();

export interface MetricsPageProps {
  prometheusUrl?: string;
  probe?: TsdbProbe;
  load?: () => Promise<MountFn>;
}

export function MetricsPage({ prometheusUrl = defaultPrometheusUrl, probe, load }: MetricsPageProps) {
  const status = useTsdbAvailable(prometheusUrl, probe);
  return (
    <Box style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <PageHeader title="Metrics" subtitle="Query collector metrics stored in the embedded TSDB." />
      {status === 'available'
        ? <MetricsIslandHost prometheusUrl={prometheusUrl} load={load} />
        : <MetricsStatus status={status} />}
    </Box>
  );
}

function MetricsStatus({ status }: { status: Exclude<TsdbStatus, 'available'> }) {
  return (
    <Center style={{ flex: 1 }}>
      {status === 'checking' && <Loader />}
      {status === 'disabled' && (
        <Alert color="gray" title="Metrics storage disabled" icon={<InfoCircledIcon />}>
          Enable the TSDB in the server storage config to query metrics.
        </Alert>
      )}
      {status === 'error' && (
        <Alert color="red" title="Metrics storage unavailable" icon={<ExclamationTriangleIcon />}>
          The metrics health check failed.
        </Alert>
      )}
    </Center>
  );
}
