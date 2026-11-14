import { createRoot } from 'react-dom/client';
import type { MetricsIsland, MountFn } from './contract';
import { IslandRoot, type Subscriber } from './IslandRoot';

export const mount: MountFn = (el, initial) => {
  let current = initial;
  let subscriber: Subscriber | undefined;
  const subscribe = (fn: Subscriber) => {
    subscriber = fn;
    fn(current);
  };
  const root = createRoot(el);
  root.render(<IslandRoot initial={initial} subscribe={subscribe} />);

  const island: MetricsIsland = {
    update(opts) {
      current = { ...current, ...opts };
      subscriber?.(current);
    },
    unmount() {
      subscriber = undefined;
      root.unmount();
    },
  };
  return island;
};
