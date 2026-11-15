import type { TracesMountOptions } from './contract';
import { TracesIslandRoot } from './TracesIslandRoot';
import { createMount } from './mount';

export const mount = createMount<TracesMountOptions>(TracesIslandRoot);
