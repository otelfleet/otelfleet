import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const dirname = path.dirname(fileURLToPath(import.meta.url));

// FIXME: @perses-dev/logs-table-plugin@0.4.1 imports ./ansiColors.css but does not ship it; this is its compiled copy.
const logsTableAnsiColors = path.resolve(
  dirname,
  'node_modules/@perses-dev/logs-table-plugin/__mf/css/async/__federation_expose_LogsTable.eedb54d8.css',
);

// lib mode leaves process.env.NODE_ENV in place, so React would ship its dev build.
export default defineConfig({
  plugins: [react()],
  define: { 'process.env.NODE_ENV': '"production"' },
  resolve: {
    alias: [{ find: /^\.\/ansiColors\.css$/, replacement: logsTableAnsiColors }],
  },
  build: {
    outDir: path.resolve(dirname, '../public/metrics'),
    emptyOutDir: true,
    lib: {
      entry: {
        metrics: path.resolve(dirname, 'src/mount-metrics.tsx'),
        logs: path.resolve(dirname, 'src/mount-logs.tsx'),
        traces: path.resolve(dirname, 'src/mount-traces.tsx'),
      },
      formats: ['es'],
      fileName: (_, name) => `${name}.js`,
      cssFileName: 'metrics',
    },
  },
});
