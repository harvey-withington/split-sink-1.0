import { test as base, chromium, expect, type Browser, type Locator, type Page } from '@playwright/test'
import { execFileSync, spawn, type ChildProcess } from 'node:child_process'
import { randomBytes } from 'node:crypto'
import { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createServer, type AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'

// The real app with settings of its own, and its window as Playwright's page.

const builds = process.env.SPLITSINK_E2E ?? ''

const wait = (ms: number) => new Promise((done) => setTimeout(done, ms))

const freePort = () =>
  new Promise<number>((done) => {
    const server = createServer().listen(0, '127.0.0.1', () => {
      const { port } = server.address() as AddressInfo
      server.close(() => done(port))
    })
  })

const git = (cwd: string, ...args: string[]) => execFileSync('git', args, { cwd, encoding: 'utf8' }).trim()

export class SplitSink {
  readonly dir = mkdtempSync(join(tmpdir(), 'split-sink-window-'))
  readonly root = join(this.dir, 'Harbour film')
  /** A folder that plays the USB drive. */
  readonly drive = join(this.dir, 'drive')
  /** Logins are this Windows user's, so the name has to be nobody else's. */
  readonly account = `e2e-${randomBytes(4).toString('hex')}`
  page!: Page

  private readonly env: NodeJS.ProcessEnv
  private app: ChildProcess | undefined
  private browser: Browser | undefined

  constructor() {
    for (const folder of [this.root, this.drive]) mkdirSync(folder)
    this.env = { ...process.env, SPLITSINK_DATA_DIR: join(this.dir, 'data'), GIT_CEILING_DIRECTORIES: this.dir }
    git(this.root, 'init', '-q', '-b', 'main')
    git(this.root, 'config', 'user.name', 'T')
    git(this.root, 'config', 'user.email', 't@example.com')
  }

  /** Starts the app with what Explorer would give it. */
  async start(...args: string[]): Promise<void> {
    const port = await freePort()
    const env = { ...this.env, SPLITSINK_E2E_BROWSER: `--remote-debugging-port=${port}` }
    this.app = spawn(join(builds, 'SplitSink.exe'), args, { env, stdio: 'ignore' })
    for (const limit = Date.now() + 40_000; ; await wait(200)) {
      try {
        this.browser = await chromium.connectOverCDP(`http://127.0.0.1:${port}`)
        break
      } catch (err) {
        if (Date.now() > limit) throw err
      }
    }
    await expect.poll(() => this.browser?.contexts()[0]?.pages().length).toBeGreaterThan(0)
    this.page = this.browser.contexts()[0].pages()[0]
  }

  /** A second launch, which the running app answers. */
  launch(...args: string[]): void {
    execFileSync(join(builds, 'SplitSink.exe'), args, { env: this.env })
  }

  /** The MCP server beside the app, given one tool to call. */
  async callTool(name: string, args: object): Promise<string> {
    const server = spawn(join(builds, 'split-sink.exe'), ['mcp'], { env: this.env })
    try {
      const lines: string[] = []
      server.stdout.on('data', (data: Buffer) => lines.push(data.toString()))
      const send = (message: object) => server.stdin.write(`${JSON.stringify({ jsonrpc: '2.0', ...message })}\n`)
      const clientInfo = { name: 'claude-code', title: 'Claude Code', version: '1' }
      send({ id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18', capabilities: {}, clientInfo } })
      send({ method: 'notifications/initialized' })
      send({ id: 2, method: 'tools/call', params: { name, arguments: args } })
      let answer: string | undefined
      await expect.poll(() => (answer = lines.join('').split('\n').find((line) => line.includes('"id":2')))).toBeTruthy()
      return answer ?? ''
    } finally {
      server.kill()
    }
  }

  write(name: string, text: string, under = this.root): void {
    mkdirSync(dirname(join(under, name)), { recursive: true })
    writeFileSync(join(under, name), text)
  }

  read(name: string, under = this.root): string | undefined {
    return existsSync(join(under, name)) ? readFileSync(join(under, name), 'utf8') : undefined
  }

  /** The project's files on the drive. */
  get online(): string {
    return join(this.drive, 'Split Sink', 'Harbour film')
  }

  git(...args: string[]): string {
    return git(this.root, ...args)
  }

  // What a user does.

  async addProject(): Promise<void> {
    await this.start('--add-project', this.root)
    await this.page.getByRole('button', { name: 'Add', exact: true }).click()
    await expect(this.destinationOf('footage')).toBeVisible()
  }

  destinationOf(folder: string): Locator {
    return this.page.getByRole('combobox', { name: `Where ${folder} goes` })
  }

  /** Opens a section of the settings. */
  async openSetting(tab: string, title: string): Promise<void> {
    const { page } = this
    await page.getByRole('button', { name: 'Settings' }).click()
    await page.getByRole('tab', { name: tab }).click()
    const fold = page.getByRole('region', { name: title, exact: true }).getByRole('heading').getByRole('button')
    if ((await fold.getAttribute('aria-expanded')) === 'false') await fold.click()
  }

  /** Connects the drive in Settings, and sends footage there. */
  async sendFootageToDrive(): Promise<void> {
    const { page } = this
    await this.openSetting('Accounts', 'Accounts')
    await page.getByRole('dialog').getByRole('combobox', { name: 'Where' }).selectOption('folder')
    await page.getByLabel('Nickname').fill(this.account)
    await page.getByLabel('Folder', { exact: true }).fill(this.drive)
    await page.getByRole('button', { name: 'Connect', exact: true }).click()
    await expect(page.getByText(`${this.account} is connected.`)).toBeVisible()
    await page.keyboard.press('Escape')
    await this.destinationOf('footage').selectOption(`cloud:${this.account}`)
  }

  async sync(): Promise<void> {
    await this.page.getByRole('button', { name: 'Sync Harbour film' }).click()
  }

  async syncTo(status: string): Promise<void> {
    await this.sync()
    await expect(this.page.getByText(status, { exact: true }).first()).toBeVisible()
  }

  get connected(): boolean {
    return this.browser?.isConnected() ?? false
  }

  /** Keeps the app's log, if it got as far as writing one. */
  keepLog(to: string): void {
    const log = join(this.dir, 'data', 'split-sink.log')
    if (existsSync(log)) copyFileSync(log, to)
  }

  async end(): Promise<void> {
    await this.browser?.close().catch(() => undefined)
    if (this.app?.exitCode === null) {
      const gone = new Promise((done) => this.app?.once('exit', done))
      this.app.kill()
      await gone
    }
    try {
      execFileSync('cmdkey', [`/delete:SplitSink:place:${this.account}`], { stdio: 'ignore' })
    } catch {
      // It was never connected.
    }
    for (let tries = 0; tries < 40; tries++) {
      try {
        return rmSync(this.dir, { recursive: true, force: true })
      } catch {
        await wait(250) // its window takes a while to let go
      }
    }
  }
}

export const test = base.extend<{ app: SplitSink }>({
  app: async ({}, use, info) => {
    const app = new SplitSink()
    await use(app)
    try {
      if (info.status !== info.expectedStatus) {
        app.keepLog(info.outputPath('split-sink.log'))
        if (app.connected) await app.page.screenshot({ path: info.outputPath('window.png') })
      }
    } finally {
      await app.end()
    }
  },
})

export { expect }
