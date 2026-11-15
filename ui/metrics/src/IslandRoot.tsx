import { useMemo } from 'react';
import type { MetricsMountOptions } from './contract';
import { prometheusDatasource } from './datasource';
import type { IslandRootProps } from './mount';
import { IslandProviders } from './providers';
import { MetricsDashboard } from './MetricsDashboard';
import { useIslandOptions } from './useIslandOptions';

export function MetricsIslandRoot(props: IslandRootProps<MetricsMountOptions>) {
  const [opts, fetchFn] = useIslandOptions(props);
  const datasources = useMemo(() => [prometheusDatasource(opts.prometheusUrl)], [opts.prometheusUrl]);
  return (
    <IslandProviders colorScheme={opts.colorScheme} datasources={datasources} fetchFn={fetchFn}>
      <MetricsDashboard prometheusUrl={opts.prometheusUrl} />
    </IslandProviders>
  );
}
