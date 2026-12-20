import { useMemo } from 'react';
import { Alert, Box, Center, Code, Loader, Stack } from '@mantine/core';
import { ExclamationTriangleIcon, InfoCircledIcon } from '@radix-ui/react-icons';
import { apiBaseUrl } from '../api/auth';
import { PageHeader } from '../components/page/PageHeader';
import { prometheusDatasource } from '../observability/datasource';
import { ObservabilityProvider } from '../observability/ObservabilityProvider';
import { useBackendAvailable, type BackendProbe, type BackendStatus } from '../observability/useBackendAvailable';
import type { GraphDefinition } from '../components/dashboard/Dashboard';
import { Dashboard } from '../components/dashboard/Dashboard';

const defaultPrometheusUrl = new URL('/prometheus', apiBaseUrl).toString();

export interface MetricsPageProps {
  prometheusUrl?: string;
  probe?: BackendProbe;
}

export function MetricsPage({ prometheusUrl = defaultPrometheusUrl, probe }: MetricsPageProps) {
  const status = useBackendAvailable(`${prometheusUrl}/-/healthy`, probe);
  const datasources = useMemo(() => [prometheusDatasource(prometheusUrl)], [prometheusUrl]);

  const collectorCpu: GraphDefinition = {
    type: 'timeseries',
    title: 'Collector CPU',
    unit: 'percent-decimal',
    queries: [{ expr: 'rate(otelcol_process_cpu_seconds[5m])', legend: '{{service.instance.id}}' }]
  }

  const heapAlloc: GraphDefinition = {
    type: 'timeseries',
    title: 'Collector heap allocs',
    unit : 'bytes',
    queries: [{expr: 'otelcol_process_runtime_heap_alloc_bytes', legend : '{{ service.instance.id }}'}]
  }

  return (
    <Box style={{ flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <PageHeader title="Metrics" />
      {status === 'available'
        ? (
          <ObservabilityProvider datasources={datasources}>
            <Stack style={{ flex: 1, minHeight: 0 }}>
              <Box style={{ flex: 1, minHeight: 0 }}>
                <Dashboard graph={collectorCpu}/>
              </Box>
              <Box style={{ flex: 1, minHeight: 0 }}>
                <Dashboard graph={heapAlloc}/>
              </Box>
            </Stack>
            
          </ObservabilityProvider>
        )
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
