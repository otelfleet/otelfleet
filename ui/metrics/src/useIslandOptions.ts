import { useEffect, useMemo, useState } from 'react';
import type { FetchFn } from '@perses-dev/client';
import { newFetchFn } from './fetch';
import type { IslandRootProps } from './mount';

export function useIslandOptions<O extends { onUnauthenticated: () => void }>({ initial, subscribe }: IslandRootProps<O>): [O, FetchFn] {
  const [opts, setOpts] = useState(initial);
  useEffect(() => subscribe(setOpts), [subscribe]);
  const { onUnauthenticated } = opts;
  const fetchFn = useMemo(() => newFetchFn(onUnauthenticated), [onUnauthenticated]);
  return [opts, fetchFn];
}
