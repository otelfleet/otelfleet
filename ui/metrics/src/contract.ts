export type ColorScheme = 'light' | 'dark';

export interface MountOptions {
  prometheusUrl: string;
  colorScheme: ColorScheme;
  onUnauthenticated: () => void;
}

export interface MetricsIsland {
  update(opts: Partial<MountOptions>): void;
  unmount(): void;
}

export type MountFn = (el: HTMLElement, opts: MountOptions) => MetricsIsland;
