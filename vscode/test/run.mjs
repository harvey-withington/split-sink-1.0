// Bundles the tests and runs them with Node's own test runner. They don't need
// VS Code: what does is tried in it by hand, or by test/inside.
import { build } from 'esbuild'
import { spawnSync } from 'node:child_process'
import { join } from 'node:path'

process.chdir(join(import.meta.dirname, '..'))
await build({ entryPoints: ['test/session.test.ts'], outfile: 'out/test/session.test.cjs', bundle: true, platform: 'node', format: 'cjs' })
process.exitCode = spawnSync(process.execPath, ['--test', 'out/test/session.test.cjs'], { stdio: 'inherit' }).status ?? 1
