import { useEffect, useRef, useState } from 'react';
import { Alert, Box, Center, Loader, useComputedColorScheme } from '@mantine/core';
import { ExclamationTriangleIcon } from '@radix-ui/react-icons';
import type { ColorScheme, Island, MountFn } from '../../metrics/src/contract';
import { login } from '../api/auth';

type HostOptions<O> = Omit<O, 'colorScheme' | 'onUnauthenticated'>;

export interface IslandHostProps<O extends { colorScheme: ColorScheme }> {
  load: () => Promise<MountFn<O>>;
  options: HostOptions<O>;
  errorTitle: string;
}

// Mounts once per load. Later option and color scheme changes go through
// island.update, so callers must keep options referentially stable.
export function IslandHost<O extends { colorScheme: ColorScheme; onUnauthenticated: () => void }>({ load, options, errorTitle }: IslandHostProps<O>) {
  const hostRef = useRef<HTMLDivElement>(null);
  const colorScheme = useComputedColorScheme('light');
  const initial = useRef({ ...options, colorScheme, onUnauthenticated: login } as O);
  const [island, setIsland] = useState<Island<O> | null>(null);
  const [error, setError] = useState<Error | null>(null);

  useEffect(() => {
    let cancelled = false;
    let mounted: Island<O> | undefined;
    setError(null);
    load()
      .then((mount) => {
        if (cancelled || !hostRef.current) return;
        mounted = mount(hostRef.current, initial.current);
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
  }, [load]);

  useEffect(() => {
    island?.update({ ...options, colorScheme } as Partial<O>);
  }, [island, options, colorScheme]);

  return (
    <Box style={{ position: 'relative', flex: 1, minHeight: 0, display: 'flex', flexDirection: 'column' }}>
      <div ref={hostRef} style={{ flex: 1, minHeight: 0 }} />
      {!island && (
        <Center style={{ position: 'absolute', inset: 0 }}>
          {error ? (
            <Alert color="red" title={errorTitle} icon={<ExclamationTriangleIcon />}>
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
