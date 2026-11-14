import type { MountFn } from '../../metrics/src/contract';

export const stubMount: MountFn = (el, opts) => {
  const render = (scheme: string) => {
    el.textContent = `Metrics island mounted (${scheme}) against ${opts.prometheusUrl}`;
  };
  render(opts.colorScheme);
  return {
    update: (next) => render(next.colorScheme ?? opts.colorScheme),
    unmount: () => { el.textContent = ''; },
  };
};

export const loadStub = () => Promise.resolve(stubMount);
export const loadNever = () => new Promise<MountFn>(() => {});
export const loadFailing = () => Promise.reject(new Error('Failed to fetch dynamically imported module: /ui/metrics/metrics.js'));
