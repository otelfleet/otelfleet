export type ColorScheme = 'light' | 'dark';

interface BaseMountOptions {
  colorScheme: ColorScheme;
  onUnauthenticated: () => void;
}

export interface MetricsMountOptions extends BaseMountOptions {
  prometheusUrl: string;
}

export interface LogsMountOptions extends BaseMountOptions {
  victoriaLogsUrl: string;
}

export interface TracesMountOptions extends BaseMountOptions {
  victoriaTracesUrl: string;
}

export interface Island<O> {
  update(opts: Partial<O>): void;
  unmount(): void;
}

export type MountFn<O> = (el: HTMLElement, opts: O) => Island<O>;
