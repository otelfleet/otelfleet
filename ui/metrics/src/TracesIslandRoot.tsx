import { useMemo } from 'react';
import type { TracesMountOptions } from './contract';
import { tempoDatasource } from './datasource';
import type { IslandRootProps } from './mount';
import { IslandProviders } from './providers';
import { TracesDashboard } from './TracesDashboard';
import { useIslandOptions } from './useIslandOptions';

export function TracesIslandRoot(props: IslandRootProps<TracesMountOptions>) {
  const [opts, fetchFn] = useIslandOptions(props);
  const datasources = useMemo(() => [tempoDatasource(opts.victoriaTracesUrl)], [opts.victoriaTracesUrl]);
  return (
    <IslandProviders colorScheme={opts.colorScheme} datasources={datasources} fetchFn={fetchFn}>
      <TracesDashboard />
    </IslandProviders>
  );
}
