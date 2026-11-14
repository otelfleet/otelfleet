import type { MountFn } from '../../metrics/src/contract';

const islandBaseUrl = `${import.meta.env.BASE_URL}metrics/`;

export async function loadIsland(): Promise<MountFn> {
  injectIslandStylesOnce();
  const module: { mount: MountFn } = await import(/* @vite-ignore */ `${islandBaseUrl}metrics.js`);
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
