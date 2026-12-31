import assert from 'node:assert/strict'
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from 'node:fs'
import { createServer, type Server, type Socket } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { after, test } from 'node:test'
import { dataDirOf, findApps, pipeOf, type Place } from '../src/locate'
import { Session } from '../src/session'

const temp = mkdtempSync(join(tmpdir(), 'split-sink-vscode-'))
after(() => rmSync(temp, { recursive: true, force: true }))

/** An app that has the projects at roots on its list. */
class FakeApp {
  readonly asked: { method: string; params: Record<string, unknown> }[] = []
  readonly sockets = new Set<Socket>()
  protocol = 1
  /** What the everyday app syncs, if this is a test build. */
  elsewhere: string[] = []
  private server: Server | undefined

  constructor(
    readonly place: Place,
    public roots: string[],
  ) {}

  state() {
    return { version: '1', paused: false, accounts: [], projects: this.roots.map((root) => ({ root, name: root })) }
  }

  start(): Promise<void> {
    this.server = createServer((socket) => {
      this.sockets.add(socket)
      socket.on('error', () => {})
      let rest = ''
      socket.on('data', (data) => {
        const lines = (rest + data.toString()).split('\n')
        rest = lines.pop() ?? ''
        for (const line of lines) this.answer(socket, JSON.parse(line))
      })
    })
    return new Promise((resolve) => this.server?.listen(this.place.pipe, resolve))
  }

  private answer(socket: Socket, { id, method, params }: { id?: number; method: string; params: Record<string, unknown> }): void {
    this.asked.push({ method, params })
    const send = (message: object) => {
      // In two parts, as a pipe may deliver it.
      const text = `${JSON.stringify({ jsonrpc: '2.0', ...message })}\n`
      socket.write(text.slice(0, 7))
      socket.write(text.slice(7))
    }
    if (method === 'hello' && params.protocol !== this.protocol) {
      send({ id, error: { message: 'of different ages', data: { reason: 'protocol' } } })
      socket.end()
    } else if (method === 'watch') send({ method: 'changed', params: this.state() })
    else if (method === 'state') send({ id, result: this.state() })
    else if (method === 'find') {
      const root = this.roots.find((one) => String(params.folder).startsWith(one))
      const other = this.elsewhere.find((one) => String(params.folder).startsWith(one))
      send({ id, result: { root: root ?? other ?? '', listed: root !== undefined, elsewhere: !root && other !== undefined } })
    } else if (method === 'fail') send({ id, error: { message: 'no such thing', data: { reason: 'failed' } } })
    else send({ id, result: {} })
  }

  changed(): void {
    for (const socket of this.sockets) socket.write(`${JSON.stringify({ method: 'changed', params: this.state() })}\n`)
  }

  stop(): Promise<void> {
    for (const socket of this.sockets) socket.destroy()
    return new Promise((resolve) => this.server?.close(() => resolve()))
  }
}

let count = 0
const placeAt = (name: string): Place => ({ exe: `${name}.exe`, pipe: pipeOf(join(temp, `${name}${++count}`)), tooOld: false })

async function until(what: string, isTrue: () => boolean): Promise<void> {
  for (const limit = Date.now() + 5000; !isTrue(); await new Promise((resolve) => setTimeout(resolve, 10))) {
    if (Date.now() > limit) assert.fail(`never: ${what}`)
  }
}

test('the pipe is the one that the app listens on', () => {
  // The same example as in app/internal/instance.
  const pipe = '\\\\.\\pipe\\split-sink-1bb89925399b3da8-control'
  assert.equal(pipeOf('C:\\Users\\Someone\\AppData\\Roaming\\SplitSink'), pipe)
  assert.equal(pipeOf('c:/users/someone/appdata/x/../roaming/splitsink/'), pipe)
})

test('each app keeps its settings in its own place', async () => {
  const env = { APPDATA: 'C:\\R', LOCALAPPDATA: temp }
  assert.equal(dataDirOf('D:\\x\\SplitSink.exe', env), 'C:\\R\\SplitSink')
  assert.equal(dataDirOf('D:\\x\\SplitSinkNext.exe', env), 'C:\\R\\SplitSinkNext')
  assert.equal(dataDirOf('D:\\x\\SplitSink.exe', { ...env, SPLITSINK_DATA_DIR: 'E:\\try' }), 'E:\\try')
  const exe = join(temp, 'zip', 'SplitSink.exe')
  mkdirSync(join(temp, 'zip'))
  writeFileSync(exe, '')
  writeFileSync(join(temp, 'zip', 'portable'), '')
  assert.deepEqual(await findApps(exe, env), [{ exe, pipe: pipeOf(join(temp, 'zip', 'data')), tooOld: true }])
  assert.deepEqual(await findApps(join(temp, 'nowhere.exe'), env), [])
})

test('a window follows its project, and the app that has it', async (t) => {
  const everyday = new FakeApp(placeAt('everyday'), ['D:\\other'])
  const next = new FakeApp(placeAt('next'), [])
  let changes = 0
  const session = new Session('VS Code', async () => [everyday.place, next.place], () => changes++)
  t.after(async () => {
    session.close()
    await Promise.all([everyday.stop(), next.stop()])
  })

  await session.open(['D:\\film\\shots'])
  assert.equal(session.now, 'stopped')
  await assert.rejects(session.call('state'), /isn't running/)

  await everyday.start()
  await session.look()
  assert.equal(session.now, 'none')
  assert.equal(session.app, everyday.place)
  assert.deepEqual(everyday.asked[0], { method: 'hello', params: { protocol: 1, kind: 'editor', name: 'VS Code' } })

  next.roots = ['D:\\film']
  await next.start()
  await session.look()
  assert.equal(session.now, 'project')
  assert.equal(session.app, next.place)
  assert.deepEqual(session.projects.map(({ root }) => root), ['D:\\film'])
  await assert.rejects(session.call('fail'), /no such thing/)

  // Taken off the list in the app.
  next.roots = []
  next.changed()
  await until('off the list', () => session.now === 'none')
  assert.deepEqual(session.projects, [])
  await session.open(['D:\\other'])
  assert.equal(session.now, 'project')
  assert.equal(session.app, everyday.place)

  await everyday.stop()
  await until('noticed that the app quit', () => session.now === 'none') // the other one still runs
  await session.open([])
  assert.equal(session.now, 'noFolder')
  assert.ok(changes > 5)
})

test('a project of the everyday app is not offered to a test build', async (t) => {
  const next = new FakeApp(placeAt('next'), [])
  next.elsewhere = ['D:\\film']
  await next.start()
  const session = new Session('VS Code', async () => [next.place], () => {})
  t.after(async () => {
    session.close()
    await next.stop()
  })
  await session.open(['D:\\film\\shots'])
  assert.equal(session.now, 'elsewhere')
  // Taken off the list there, and added here.
  next.elsewhere = []
  next.roots = ['D:\\film']
  await session.look()
  assert.equal(session.now, 'project')
})

test('an app of another age is said to be that', async (t) => {
  const old = new FakeApp(placeAt('old'), [])
  old.protocol = 7
  await old.start()
  const session = new Session('VS Code', async () => [old.place], () => {})
  t.after(async () => {
    session.close()
    await old.stop()
  })
  await session.open(['D:\\film'])
  assert.equal(session.now, 'refused')
  old.place.tooOld = true
  await session.look()
  assert.deepEqual([session.now, session.app], ['refused', undefined])
})

test('a project is noticed when the app is not there', async () => {
  const root = join(temp, 'film')
  mkdirSync(join(root, '.split-sink'), { recursive: true })
  writeFileSync(join(root, '.split-sink', 'project.json'), '{}')
  const session = new Session('VS Code', async () => [], () => {})
  await session.open([join(root, 'shots')])
  assert.deepEqual([session.now, session.inProject], ['missing', true])
  await session.open([temp])
  assert.equal(session.inProject, false)
})
