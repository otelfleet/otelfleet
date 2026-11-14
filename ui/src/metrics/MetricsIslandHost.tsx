import { useEffect, useRef, useState } from 'react';
import { Alert, Box, Center, Loader, useComputedColorScheme } from '@mantine/core';
import { ExclamationTriangleIcon } from '@radix-ui/react-icons';
import type { MetricsIsland, MountFn } from '../../metrics/src/contract';
import { login } from '../api/auth';
import { loadIsland } from './loadIsland';

export interface MetricsIslandHostProps {
  prometheusUrl: string;
  load?: () => Promise<MountFn>;
}

export function MetricsIslandHost({ prometheusUrl, load = loadIsland }: MetricsIslandHostProps) {
  const hostRef = useRef<HTMLDivElement>(null);
  const colorScheme = useComputedColorScheme('light');
  const initialColorScheme = useRef(colorScheme);
  const [island, setIsland] = useState<MetricsIsland | null>(null);
  const [error, setError] = useState<Error | null>(null);

  useEffect(() => {
    let cancelled = false;
    let mounted: MetricsIsland | undefined;
    setError(null);
    load()
      .then((mount) => {
        if (cancelled || !hostRef.current) return;
        mounted = mount(hostRef.current, {
          prometheusUrl,
          colorScheme: initialColorScheme.current,
          onUnauthenticated: login,
        });
        setIsland(mounted);
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(err instanceof Error ? err : new Error(String(err)));
      });
    return () => {
      cancelled = true;
      mounted?.unmount();
      setIsland(null);
    };
  }, [load, prometheusUrl]);

  useEffect(() => {
    island?.update({ colorScheme });
  }, [island, colorScheme]);

  return (
    <Box style={{ position: 'relative', flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <div ref={hostRef} style={{ flex: 1, minHeight: 0 }} />
      {!island && (
        <Center style={{ position: 'absolute', inset: 0 }}>
          {error ? (
            <Alert color="red" title="Could not load metrics" icon={<ExclamationTriangleIcon />}>
              {error.message}
            </Alert>
          ) : (
            <Loader />
          )}
        </Center>
      )}
    </Box>
  );
}
