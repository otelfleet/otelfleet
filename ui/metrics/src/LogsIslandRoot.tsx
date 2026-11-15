import { useMemo } from 'react';
import type { LogsMountOptions } from './contract';
import { victoriaLogsDatasource } from './datasource';
import { LogsDashboard } from './LogsDashboard';
import type { IslandRootProps } from './mount';
import { IslandProviders } from './providers';
import { useIslandOptions } from './useIslandOptions';

export function LogsIslandRoot(props: IslandRootProps<LogsMountOptions>) {
  const [opts, fetchFn] = useIslandOptions(props);
  const datasources = useMemo(() => [victoriaLogsDatasource(opts.victoriaLogsUrl)], [opts.victoriaLogsUrl]);
  return (
    <IslandProviders colorScheme={opts.colorScheme} datasources={datasources} fetchFn={fetchFn}>
      <LogsDashboard />
    </IslandProviders>
  );
}
