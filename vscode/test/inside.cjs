// Runs inside VS Code, started by inside.mjs, with a real app and a real project.
const assert = require('node:assert/strict')
const { existsSync, writeFileSync } = require('node:fs')
const { join } = require('node:path')
const vscode = require('vscode')

async function until(what, isTrue) {
  for (const limit = Date.now() + 40_000; ; await new Promise((resolve) => setTimeout(resolve, 100))) {
    const got = await isTrue()
    if (got) return got
    if (Date.now() > limit) assert.fail(`never: ${what}`)
  }
}

exports.run = async () => {
  const root = vscode.workspace.workspaceFolders[0].uri.fsPath
  const session = await vscode.extensions.getExtension('good-egg-software.split-sink').activate()
  const { window, commands } = vscode

  assert.deepEqual([session.now, session.inProject], ['stopped', true])
  await commands.executeCommand('splitSink.folders.focus')
  await commands.executeCommand('splitSink.start')
  assert.equal(session.now, 'unlisted')
  await commands.executeCommand('splitSink.add')
  await until('added', () => session.now === 'project' && session.projects.length === 1)

  // The answers a user would give.
  let picks
  window.showQuickPick = async (items) => (picks = items).find((item) => item.to === 'nowhere')
  window.showInputBox = async () => 'From the editor'
  window.showWarningMessage = async (text) => assert.fail(text)
  window.showErrorMessage = async (text) => assert.fail(text)

  await commands.executeCommand('splitSink.choose', { kind: 'folder', root, row: { path: 'exports' } })
  assert.deepEqual(picks.map((pick) => pick.to), ['git', 'nowhere'])
  await until('the choice', () => session.projects[0].folders.some((folder) => folder.path === 'exports' && folder.to === 'nowhere'))

  writeFileSync(join(root, 'script', 'two.md'), 'two')
  await commands.executeCommand('splitSink.sync')
  await until('synced', () => session.projects[0].status === 'synced')
  assert.equal(session.projects[0].startedBy, vscode.env.appName)

  // Time to take a picture, if inside.mjs was asked for one.
  if (process.env.SPLITSINK_PICTURE) await until('the picture', () => existsSync(process.env.SPLITSINK_PICTURE))
}
