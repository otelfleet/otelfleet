import { useMemo } from 'react';
import { Alert, Box, Center, Code, Loader } from '@mantine/core';
import { ExclamationTriangleIcon, InfoCircledIcon } from '@radix-ui/react-icons';
import type { MetricsMountOptions, MountFn } from '../../metrics/src/contract';
import { apiBaseUrl } from '../api/auth';
import { PageHeader } from '../components/page/PageHeader';
import { IslandHost } from '../metrics/IslandHost';
import { loadIsland } from '../metrics/loadIsland';
import { useBackendAvailable, type BackendProbe, type BackendStatus } from '../metrics/useBackendAvailable';

const defaultPrometheusUrl = new URL('/prometheus', apiBaseUrl).toString();
const loadMetricsIsland = () => loadIsland('metrics');

export interface MetricsPageProps {
  prometheusUrl?: string;
  probe?: BackendProbe;
  load?: () => Promise<MountFn<MetricsMountOptions>>;
}

export function MetricsPage({ prometheusUrl = defaultPrometheusUrl, probe, load = loadMetricsIsland }: MetricsPageProps) {
  const status = useBackendAvailable(`${prometheusUrl}/-/healthy`, probe);
  const options = useMemo(() => ({ prometheusUrl }), [prometheusUrl]);
  return (
    <Box style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <PageHeader title="Metrics" />
      {status === 'available'
        ? <IslandHost load={load} options={options} errorTitle="Could not load metrics" />
        : <MetricsStatus status={status} />}
    </Box>
  );
}

function MetricsStatus({ status }: { status: Exclude<BackendStatus, 'available'> }) {
  return (
    <Center style={{ flex: 1 }}>
      {status === 'checking' && <Loader />}
      {status === 'disabled' && (
        <Alert color="gray" title="Metrics storage disabled" icon={<InfoCircledIcon />}>
          Enable <Code>storage.embedded.metrics</Code> in the server storage config to query metrics.
        </Alert>
      )}
      {status === 'error' && (
        <Alert color="red" title="Metrics storage unavailable" icon={<ExclamationTriangleIcon />} />
      )}
    </Center>
  );
}
