import type { ColorScheme, MountFn } from '../../metrics/src/contract';

function stubMount<O extends { colorScheme: ColorScheme }>(label: string): MountFn<O> {
  return (el, opts) => {
    const render = (scheme: ColorScheme) => {
      el.textContent = `${label} island mounted (${scheme})`;
    };
    render(opts.colorScheme);
    return {
      update: (next) => render(next.colorScheme ?? opts.colorScheme),
      unmount: () => { el.textContent = ''; },
    };
  };
}

export const loadStub = <O extends { colorScheme: ColorScheme }>(label: string) => () => Promise.resolve(stubMount<O>(label));
export const loadNever = <O>() => new Promise<MountFn<O>>(() => {});
export const loadFailing = <O>() => Promise.reject<MountFn<O>>(new Error('Failed to fetch dynamically imported module: /ui/metrics/metrics.js'));
