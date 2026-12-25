/// <reference types="vitest/config" />
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { tanstackRouter } from '@tanstack/router-plugin/vite';

// https://vite.dev/config/
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { storybookTest } from '@storybook/addon-vitest/vitest-plugin';
import { playwright } from '@vitest/browser-playwright';
const dirname = typeof __dirname !== 'undefined' ? __dirname : path.dirname(fileURLToPath(import.meta.url));

// FIXME: @perses-dev/logs-table-plugin@0.4.1 imports ./ansiColors.css but does not ship it; this is its compiled copy.
const logsTableAnsiColors = path.resolve(
  dirname,
  'node_modules/@perses-dev/logs-table-plugin/__mf/css/async/__federation_expose_LogsTable.eedb54d8.css',
);

// More info at: https://storybook.js.org/docs/next/writing-tests/integrations/vitest-addon
export default defineConfig({
  base: '/ui/',
  build: {
    outDir: path.resolve(dirname, '../pkg/services/ui/dist'),
    emptyOutDir: true,
    // cacheDir : '.vite',
    target : 'esnext', // Target modern Javascript only
    sourcemap : false,
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [{ name: 'vendor', test: /node_modules/ }],
        },
      },
    }
  },
  resolve: {
    alias: [
      { find: /^\.\/ansiColors\.css$/, replacement: logsTableAnsiColors },
      // FIXME: Perses deep-imports mdi-material-ui's CJS icons, which esbuild pre-bundling wraps as { default }.
      { find: /^mdi-material-ui\/(?!esm\/)(.+)$/, replacement: 'mdi-material-ui/esm/$1' },
    ],
  },
  plugins: [tanstackRouter({
    target: 'react',
    autoCodeSplitting: true,
    parallel : true,
  }), react()],
  test: {
    projects: [{
      extends: true,
      plugins: [
      // The plugin will run tests for the stories defined in your Storybook config
      // See options at: https://storybook.js.org/docs/next/writing-tests/integrations/vitest-addon#storybooktest
      storybookTest({
        configDir: path.join(dirname, '.storybook')
      })],
      test: {
        name: 'storybook',
        browser: {
          enabled: true,
          headless: true,
          provider: playwright({}),
          instances: [{
            browser: 'chromium'
          }]
        }
      }
    }]
  }
});