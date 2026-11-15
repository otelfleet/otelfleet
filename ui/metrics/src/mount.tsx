import type { ComponentType } from 'react';
import { createRoot } from 'react-dom/client';
import type { Island, MountFn } from './contract';

export type Subscriber<O> = (opts: O) => void;

export interface IslandRootProps<O> {
  initial: O;
  subscribe: (fn: Subscriber<O>) => void;
}

export function createMount<O>(Root: ComponentType<IslandRootProps<O>>): MountFn<O> {
  return (el, initial) => {
    let current = initial;
    let subscriber: Subscriber<O> | undefined;
    const subscribe = (fn: Subscriber<O>) => {
      subscriber = fn;
      fn(current);
    };
    const root = createRoot(el);
    root.render(<Root initial={initial} subscribe={subscribe} />);

    const island: Island<O> = {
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
}
