import { connect, type Socket } from 'node:net'

// The app's control channel: JSON-RPC 2.0 over a named pipe, one message a line.
// See docs/decisions/0004-control-channel.md.

const protocol = 1

interface Message {
  id?: number
  method?: string
  params?: unknown
  result?: unknown
  error?: { message: string; data?: { reason?: string } }
}

/** What the app said no to, or couldn't do. */
export class AppError extends Error {
  constructor(
    message: string,
    /** 'protocol' if the two are too far apart in age. */
    readonly reason: string,
  ) {
    super(message)
  }
}

export class Connection {
  private last = 0
  private readonly waiting = new Map<number, { resolve: (value: unknown) => void; reject: (err: Error) => void }>()
  private rest = ''

  /** Called when the app is gone. */
  onclose: () => void = () => {}
  /** Called with the app's state, once `watch` was called. */
  onchanged: (state: unknown) => void = () => {}

  private constructor(private readonly socket: Socket) {
    socket.setEncoding('utf8')
    socket.on('data', (text: string) => this.read(text))
    socket.on('error', () => socket.destroy())
    socket.on('close', () => {
      for (const { reject } of this.waiting.values()) reject(new AppError('Split Sink quit before it answered.', 'gone'))
      this.waiting.clear()
      this.onclose()
    })
  }

  /** Connects to a running app; undefined if there is none. */
  static async open(pipe: string, name: string): Promise<Connection | undefined> {
    const socket = await new Promise<Socket | undefined>((resolve) => {
      const trying = connect(pipe, () => resolve(trying))
      trying.once('error', () => resolve(undefined))
    })
    if (!socket) return undefined
    const connection = new Connection(socket)
    try {
      await connection.call('hello', { protocol, kind: 'editor', name })
    } catch (err) {
      connection.close()
      throw err
    }
    return connection
  }

  call<Result>(method: string, params: object = {}): Promise<Result> {
    const id = ++this.last
    return new Promise<Result>((resolve, reject) => {
      if (this.socket.destroyed) return reject(new AppError("Split Sink isn't running.", 'gone'))
      this.waiting.set(id, { resolve: resolve as (value: unknown) => void, reject })
      this.send({ id, method, params })
    })
  }

  watch(): void {
    this.send({ method: 'watch' })
  }

  close(): void {
    this.socket.destroy()
  }

  private send(message: Message): void {
    this.socket.write(`${JSON.stringify({ jsonrpc: '2.0', ...message })}\n`)
  }

  private read(text: string): void {
    const lines = (this.rest + text).split('\n')
    this.rest = lines.pop() ?? ''
    for (const line of lines) {
      const message = JSON.parse(line) as Message
      if (message.method === 'changed') this.onchanged(message.params)
      const asked = message.id === undefined ? undefined : this.waiting.get(message.id)
      if (!asked || message.id === undefined) continue
      this.waiting.delete(message.id)
      if (message.error) asked.reject(new AppError(message.error.message, message.error.data?.reason ?? ''))
      else asked.resolve(message.result)
    }
  }
}
