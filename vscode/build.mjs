// Bundles the extension into one file. The words and the rules for the folder tree
// are the app's own, from app/frontend.
import { build } from 'esbuild'
import { cpSync, readFileSync, readdirSync } from 'node:fs'
import { join } from 'node:path'

process.chdir(import.meta.dirname)
cpSync('../app/build/appicon.png', 'media/icon.png')
cpSync('../LICENSE', 'LICENSE')

// Only the words that the code names, or every change of the app's texts would
// look like a new version of the extension.
const sources = ['src', '../app/frontend/src/lib'].flatMap((dir) =>
  readdirSync(dir).filter((file) => file.endsWith('.ts') && !file.includes('.test.')).map((file) => readFileSync(join(dir, file), 'utf8')),
).join('\n')
const beginnings = [...sources.matchAll(/`([\w.]+\.)\$\{/g)].map(([, beginning]) => beginning) // `status.${status}`
const isNamed = (key) => sources.includes(`'${key.replace(/\.(one|other)$/, '')}'`) || beginnings.some((beginning) => key.startsWith(beginning))
const ownWords = {
  name: 'own words',
  setup({ onLoad }) {
    onLoad({ filter: /locales[\\/]en\.json$/ }, ({ path }) => ({
      contents: JSON.stringify(Object.fromEntries(Object.entries(JSON.parse(readFileSync(path, 'utf8'))).filter(([key]) => isNamed(key)))),
      loader: 'json',
    }))
  },
}

await build({
  entryPoints: ['src/extension.ts'],
  outfile: 'out/extension.js',
  bundle: true,
  platform: 'node',
  target: 'node20',
  format: 'cjs',
  external: ['vscode'],
  minify: true,
  plugins: [ownWords],
})
