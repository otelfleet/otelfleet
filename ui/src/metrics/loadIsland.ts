import type { LogsMountOptions, MetricsMountOptions, MountFn, TracesMountOptions } from '../../metrics/src/contract';

export interface IslandEntries {
  metrics: MetricsMountOptions;
  logs: LogsMountOptions;
  traces: TracesMountOptions;
}

const islandBaseUrl = `${import.meta.env.BASE_URL}metrics/`;

export async function loadIsland<E extends keyof IslandEntries>(entry: E): Promise<MountFn<IslandEntries[E]>> {
  injectIslandStylesOnce();
  const module: { mount: MountFn<IslandEntries[E]> } = await import(/* @vite-ignore */ `${islandBaseUrl}${entry}.js`);
  return module.mount;
}

function injectIslandStylesOnce() {
  const id = 'otelfleet-metrics-island-css';
  if (document.getElementById(id)) return;
  const link = document.createElement('link');
  link.id = id;
  link.rel = 'stylesheet';
  link.href = `${islandBaseUrl}metrics.css`;
  document.head.appendChild(link);
}
