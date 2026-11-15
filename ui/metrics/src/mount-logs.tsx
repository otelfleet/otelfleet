import type { LogsMountOptions } from './contract';
import { LogsIslandRoot } from './LogsIslandRoot';
import { createMount } from './mount';

export const mount = createMount<LogsMountOptions>(LogsIslandRoot);
