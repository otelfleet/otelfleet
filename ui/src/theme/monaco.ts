import type { editor } from 'monaco-editor';

export const MONACO_LIGHT_THEME = 'otelfleet-light';
export const MONACO_DARK_THEME = 'otelfleet-dark';

/**
 * Light theme for Monaco editor
 * Designed to complement Mantine's light mode
 */
export const lightTheme: editor.IStandaloneThemeData = {
  base: 'vs',
  inherit: true,
  rules: [
    { token: 'comment', foreground: '6a737d', fontStyle: 'italic' },
    { token: 'keyword', foreground: '5c68ac' },
    { token: 'string', foreground: '22863a' },
    { token: 'number', foreground: '005cc5' },
    { token: 'type', foreground: '6f42c1' },
    { token: 'key', foreground: '5474b4' },
    { token: 'delimiter', foreground: '24292e' },
    { token: 'tag', foreground: '22863a' },
    { token: 'attribute.name', foreground: '6f42c1' },
    { token: 'attribute.value', foreground: '032f62' },
  ],
  colors: {
    'editor.background': '#f5f7fb',
    'editor.foreground': '#18181b',
    'editor.lineHighlightBackground': '#e4e8ef',
    'editor.selectionBackground': '#ced8ec',
    'editorCursor.foreground': '#ff5e1f',
    'editorLineNumber.foreground': '#737373',
    'editorLineNumber.activeForeground': '#18181b',
    'editorIndentGuide.background': '#e4e8ef',
    'editorIndentGuide.activeBackground': '#cbcfd9',
    'editorBracketMatch.background': '#ced8ec80',
    'editorBracketMatch.border': '#ff5e1f',
  },
};

/**
 * Dark theme for Monaco editor
 * Designed to complement Mantine's dark mode using the custom dark palette
 */
export const darkTheme: editor.IStandaloneThemeData = {
  base: 'vs-dark',
  inherit: true,
  rules: [
    { token: 'comment', foreground: '8c8fa3', fontStyle: 'italic' },
    { token: 'keyword', foreground: '7a84ba' },
    { token: 'string', foreground: '85e89d' },
    { token: 'number', foreground: '79b8ff' },
    { token: 'type', foreground: 'b392f0' },
    { token: 'key', foreground: '79b8ff' },
    { token: 'delimiter', foreground: 'd5d7e0' },
    { token: 'tag', foreground: '85e89d' },
    { token: 'attribute.name', foreground: 'b392f0' },
    { token: 'attribute.value', foreground: '9ecbff' },
  ],
  colors: {
    'editor.background': '#0c0c0c',
    'editor.foreground': '#f5f5f5',
    'editor.lineHighlightBackground': '#191919',
    'editor.selectionBackground': '#2e333d',
    'editorCursor.foreground': '#ff5e1f',
    'editorLineNumber.foreground': '#717171',
    'editorLineNumber.activeForeground': '#a1a1a1',
    'editorIndentGuide.background': '#191919',
    'editorIndentGuide.activeBackground': '#333333',
    'editorBracketMatch.background': '#2e333d80',
    'editorBracketMatch.border': '#ff5e1f',
  },
};

/**
 * Register Monaco themes with the Monaco editor instance
 * Should be called before any editor is mounted
 */
export function defineMonacoThemes(monaco: typeof import('monaco-editor')): void {
  monaco.editor.defineTheme(MONACO_LIGHT_THEME, lightTheme);
  monaco.editor.defineTheme(MONACO_DARK_THEME, darkTheme);
}
