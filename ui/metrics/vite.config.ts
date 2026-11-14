import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const dirname = path.dirname(fileURLToPath(import.meta.url));

// lib mode leaves process.env.NODE_ENV in place, so React would ship its dev build.
export default defineConfig({
  plugins: [react()],
  define: { 'process.env.NODE_ENV': '"production"' },
  build: {
    outDir: path.resolve(dirname, '../public/metrics'),
    emptyOutDir: true,
    lib: {
      entry: path.resolve(dirname, 'src/mount.tsx'),
      formats: ['es'],
      fileName: 'metrics',
      cssFileName: 'metrics',
    },
  },
});
