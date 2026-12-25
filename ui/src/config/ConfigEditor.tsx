import { useState } from 'react';
import type * as monacoNs from 'monaco-editor';
import { Alert, Box, Button, Paper, SegmentedControl } from '@mantine/core';

import MonacoEditor, { type OnMount } from '../monaco';
import { PageHeader } from '../components/page/PageHeader';
import { useMonacoTheme } from '../hooks/useMonacoTheme';
import { DiagnosticsPanel } from '../lsp/DiagnosticsPanel';
import { LspStatusBadge } from '../lsp/LspStatusBadge';
import { useCollectorConfigLsp } from '../lsp/useCollectorConfigLsp';
import PipelineGraph from '../pipelines/Pipeline';

type ViewMode = 'editor' | 'graph' | 'split';

const DOCUMENT_URI = 'file:///collectorconfig/default.yaml';

interface ConfigEditorProps {
  initialContent: string;
  unsaved: boolean;
  saving: boolean;
  onSave: (content: string) => void;
}

export function ConfigEditor({ initialContent, unsaved, saving, onSave }: ConfigEditorProps) {
  const monacoTheme = useMonacoTheme();
  const [content, setContent] = useState(initialContent);
  const [viewMode, setViewMode] = useState<ViewMode>('split');
  const [lspSession, setLspSession] = useState<{
    monaco: typeof monacoNs;
    editor: monacoNs.editor.IStandaloneCodeEditor;
  } | null>(null);
  const lspStatus = useCollectorConfigLsp(lspSession, DOCUMENT_URI, true);

  const handleMount: OnMount = (editor, monaco) => {
    setLspSession({ monaco, editor });
    editor.onDidDispose(() => setLspSession(null));
  };

  return (
    <Box style={{ display: 'flex', flexDirection: 'column', flex: 1, height: '100%', minHeight: 0, gap: 16 }}>
      <PageHeader
        title="Default config"
        actions={
          <>
            <LspStatusBadge status={lspStatus} />
            <SegmentedControl
              value={viewMode}
              onChange={(value) => setViewMode(value as ViewMode)}
              data={[
                { label: 'Editor', value: 'editor' },
                { label: 'Split', value: 'split' },
                { label: 'Graph', value: 'graph' },
              ]}
            />
            <Button loading={saving} disabled={content.trim() === ''} onClick={() => onSave(content)}>Save</Button>
          </>
        }
      />
      {unsaved && (
        <Alert color="blue">No default config has been applied to this namespace yet; saving this config sets a new default.</Alert>
      )}
      <Box style={{ flex: 1, minHeight: 0, display: 'flex', gap: 16 }}>
        {viewMode !== 'graph' && (
          <Paper shadow="sm" radius="md" style={{ flex: 1, minWidth: 0, minHeight: 0, overflow: 'hidden' }}>
            <MonacoEditor
              value={content}
              width="100%"
              height="100%"
              defaultLanguage="yaml"
              theme={monacoTheme}
              options={{
                quickSuggestions: { other: true, strings: true },
                automaticLayout: true,
                scrollBeyondLastLine: false,
                minimap: { enabled: false },
                scrollbar: { verticalScrollbarSize: 8, horizontal: 'hidden' },
                padding: { top: 5 },
                fontSize: 13,
                fontWeight: '400',
              }}
              onMount={handleMount}
              onChange={(value) => setContent(value ?? '')}
            />
          </Paper>
        )}
        {viewMode !== 'editor' && (
          <Paper
            shadow="sm"
            radius="md"
            style={{ flex: 1, minWidth: 0, minHeight: 0, overflow: 'hidden', backgroundColor: 'var(--fleet-well)' }}
          >
            <PipelineGraph key={viewMode} value={content} />
          </Paper>
        )}
      </Box>
      {lspSession && <DiagnosticsPanel monaco={lspSession.monaco} editor={lspSession.editor} />}
    </Box>
  );
}
