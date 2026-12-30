// Bundles the extension into one file. The words and the rules for the folder tree
// are the app's own, from app/frontend.
import { build } from 'esbuild'
import { cpSync } from 'node:fs'

process.chdir(import.meta.dirname)
cpSync('../app/build/appicon.png', 'media/icon.png')
cpSync('../LICENSE', 'LICENSE')
await build({
  entryPoints: ['src/extension.ts'],
  outfile: 'out/extension.js',
  bundle: true,
  platform: 'node',
  target: 'node20',
  format: 'cjs',
  external: ['vscode'],
  minify: true,
})
