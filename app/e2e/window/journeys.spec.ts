import { rmSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test, type SplitSink } from './app.js'

// Whole journeys through the window, few and long: what single screens do is
// tested in app/frontend.

/** A project that is synced, with footage on the drive and the rest in git. */
async function synced(app: SplitSink): Promise<void> {
  app.write('script.md', 'one')
  app.write('footage/a.mov', 'a')
  app.write('footage/b.mov', 'b')
  await app.addProject()
  await app.sendFootageToDrive()
  await app.sync()
  await expect.poll(() => app.read('footage/b.mov', app.online)).toBe('b')
  // All of it: the folder is up to date before git has had its turn.
  await expect(app.page.getByText('Never synced')).toBeHidden()
}

test('a new project, from a plain folder to synced', async ({ app }) => {
  await synced(app)
  expect(app.read('footage/a.mov', app.online)).toBe('a')
  expect(app.git('ls-files').split('\n').filter((name) => !name.startsWith('.'))).toEqual(['script.md'])
  expect(app.git('status', '--porcelain')).toBe('')
  expect(app.read('.split-sink/project.json')).not.toContain(app.drive)
})

test('a file that changed on both sides is for the user to settle', async ({ app }) => {
  await synced(app)
  app.write('footage/a.mov', 'changed here')
  app.write('footage/a.mov', 'changed on another PC', app.online)
  await app.sync()
  const question = app.page.getByRole('button', { name: 'Keep both: a.mov' })
  await expect(question).toBeVisible()
  expect(app.read('footage/a.mov')).toBe('changed here')
  expect(app.read('footage/a.mov', app.online)).toBe('changed on another PC')

  await question.click()
  await expect.poll(() => app.read('footage/a.mov', app.online)).toBe('changed here')
  await expect(question).toBeHidden()
  expect(app.read(`footage/a (from ${app.account}).mov`)).toBe('changed on another PC')
})

test('a folder that is gone can be brought back', async ({ app }) => {
  await synced(app)
  rmSync(join(app.root, 'footage'), { recursive: true })
  await app.sync()
  const restore = app.page.getByRole('button', { name: /^Bring/ })
  await expect(restore).toBeVisible()
  expect(app.read('footage/a.mov', app.online)).toBe('a')
  await restore.click()
  await expect.poll(() => app.read('footage/a.mov')).toBe('a')
  expect(app.read('footage/b.mov')).toBe('b')
})

test('an AI can sync once the user allows it, and the window says who it was', async ({ app }) => {
  app.write('footage/a.mov', 'a')
  await app.addProject()
  expect(await app.callTool('list_projects', {})).toContain('AI access is off')

  const { page } = app
  await app.openSetting('General', 'AI tools')
  await page.getByLabel('Let AI tools such as Claude Code see and sync projects').check()
  await page.keyboard.press('Escape')
  app.write('script.md', 'by the AI')
  const answer = await app.callTool('sync', { folder: app.root, note: 'Written by the AI' })
  expect(answer).toContain('up to date')
  expect(app.git('log', '--format=%s', '-1')).toBe('Written by the AI')
  await expect(page.getByText('Last sync started by Claude Code.')).toBeVisible()
})
