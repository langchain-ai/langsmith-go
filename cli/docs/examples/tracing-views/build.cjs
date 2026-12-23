const { readFileSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { transform } = require('sucrase');

const source = readFileSync(join(__dirname, 'View.tsx'), 'utf8');
// Match compileCustomView in the LangSmith frontend.
const { code } = transform(source, {
  transforms: ['jsx', 'typescript', 'imports'],
  jsxPragma: 'React.createElement',
  jsxFragmentPragma: 'React.Fragment',
  production: true,
  filePath: 'view.jsx',
});
writeFileSync(join(__dirname, 'View.js'), "var React = require('react');\n" + code);
