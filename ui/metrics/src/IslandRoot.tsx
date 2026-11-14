import { useEffect, useMemo, useState } from 'react';
import type { MountOptions } from './contract';
import { newFetchFn } from './fetch';
import { IslandProviders } from './providers';
import { MetricsDashboard } from './MetricsDashboard';

export type Subscriber = (opts: MountOptions) => void;

export interface IslandRootProps {
  initial: MountOptions;
  subscribe: (fn: Subscriber) => void;
}

export function IslandRoot({ initial, subscribe }: IslandRootProps) {
  const [opts, setOpts] = useState(initial);
  useEffect(() => subscribe(setOpts), [subscribe]);

  const { onUnauthenticated } = opts;
  const fetchFn = useMemo(() => newFetchFn(onUnauthenticated), [onUnauthenticated]);

  return (
    <IslandProviders colorScheme={opts.colorScheme} prometheusUrl={opts.prometheusUrl} fetchFn={fetchFn}>
      <MetricsDashboard prometheusUrl={opts.prometheusUrl} />
    </IslandProviders>
  );
}
