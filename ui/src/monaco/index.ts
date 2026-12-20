// Only import @monaco-editor/react through this module; its default loader fetches Monaco from a CDN.
import { loader } from '@monaco-editor/react';
import * as monaco from 'monaco-editor';
import EditorWorker from 'monaco-editor/esm/vs/editor/editor.worker.js?worker';

self.MonacoEnvironment = {
  getWorker: () => new EditorWorker(),
};

loader.config({ monaco });

export * from '@monaco-editor/react';
export { default } from '@monaco-editor/react';
