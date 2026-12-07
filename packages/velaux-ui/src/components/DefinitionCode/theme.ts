// The code editors' theme: kubevela.github.io's code blocks, which use
// prism-react-renderer's github colours on a light slate background. Monaco
// reads every YAML value as a string, so YAML strings stay plain, as the
// docs draw an unquoted value.
export default {
  base: 'vs',
  inherit: true,
  rules: [
    { token: '', foreground: '393A34', background: 'F6F8FA' },
    { token: 'comment', foreground: '999988', fontStyle: 'italic' },
    { token: 'string', foreground: 'E3116C' },
    { token: 'string.yaml', foreground: '393A34' },
    { token: 'type.yaml', foreground: '00A4DB' },
    { token: 'keyword', foreground: '00009F' },
    { token: 'keyword.yaml', foreground: '36ACAA' },
    { token: 'number', foreground: '36ACAA' },
    { token: 'constant', foreground: '36ACAA' },
    { token: 'variable', foreground: '36ACAA' },
    { token: 'attribute.name', foreground: '00A4DB' },
    { token: 'function', foreground: 'D73A49' },
    { token: 'tag', foreground: '00009F' },
    { token: 'delimiter', foreground: '393A34' },
    { token: 'operators', foreground: '393A34' },
  ],
  colors: {
    'editor.foreground': '#393A34',
    'editor.background': '#F6F8FA',
    'editor.selectionBackground': '#B4D5FE',
    'editor.lineHighlightBackground': '#EEF2F7',
    'editorCursor.foreground': '#393A34',
    'editorLineNumber.foreground': '#94A3B8',
    'editorLineNumber.activeForeground': '#64748B',
    'editorWhitespace.foreground': '#CBD5E1',
    'editorIndentGuide.background': '#E2E8F0',
  },
};
