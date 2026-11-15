import type { MetricsMountOptions } from './contract';
import { MetricsIslandRoot } from './IslandRoot';
import { createMount } from './mount';

export const mount = createMount<MetricsMountOptions>(MetricsIslandRoot);
