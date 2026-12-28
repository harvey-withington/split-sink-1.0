import { render, screen } from '@testing-library/svelte'
import userEvent from '@testing-library/user-event'
import { tick } from 'svelte'
import App from './App.svelte'
import type { AppBindings, AppState } from './lib/bridge'
import { formatBytes } from './lib/format'

const base: AppState = {
  googleReady: true,
  googleProblem: '',
  googleClientPath: 'C:\\data\\google-client.json',
  accounts: ['personal'],
  launches: [{ id: 1, action: 'sync-to', path: 'D:\\video\\assets', time: '2026-12-28T10:00:00Z' }],
  upload: null,
}

let emit: (state: AppState) => void

function start(state: AppState, overrides: Partial<AppBindings> = {}): AppBindings {
  const bindings: AppBindings = {
    State: vi.fn(async () => state),
    Connect: vi.fn(async () => {}),
    CancelConnect: vi.fn(async () => {}),
    Disconnect: vi.fn(async () => {}),
    PickFolder: vi.fn(async () => 'D:\\video\\assets'),
    OpenDataFolder: vi.fn(async () => {}),
    StartUpload: vi.fn(async () => {}),
    CancelUpload: vi.fn(async () => {}),
    ...overrides,
  }
  window.go = { main: { App: bindings } }
  window.runtime = {
    EventsOn: (_event, callback) => {
      emit = callback
      return () => {}
    },
  }
  render(App)
  return bindings
}

test('without a Google client, connecting is disabled and says why', async () => {
  start({ ...base, googleReady: false, accounts: [] })
  expect(await screen.findByRole('button', { name: 'Connect an account…' })).toBeDisabled()
  expect(screen.getByText(/save it as C:\\data\\google-client\.json/)).toBeVisible()
  expect(screen.getByRole('button', { name: 'Choose a folder…' })).toBeDisabled()
})

test('uploads a picked folder and shows progress as it arrives', async () => {
  const bindings = start(base)
  await userEvent.click(await screen.findByRole('button', { name: 'Choose a folder…' }))
  expect(bindings.StartUpload).toHaveBeenCalledWith('personal', 'D:\\video\\assets')

  emit({
    ...base,
    upload: {
      folder: 'D:\\video\\assets',
      account: 'personal',
      remotePath: 'x',
      status: 'running',
      error: '',
      progress: { bytes: 5 * 1024 * 1024, totalBytes: 20 * 1024 * 1024, files: 1, totalFiles: 4 },
    },
  })
  await tick()
  expect(screen.getByText('1 of 4 files, 5 MB of 20 MB')).toBeVisible()
  expect(screen.getByRole('progressbar')).toHaveAttribute('value', '0.25')
})

test('shows an error from Go', async () => {
  start(base, { Connect: () => Promise.reject('a sign-in is already open in the browser') })
  await userEvent.click(await screen.findByRole('button', { name: 'Connect an account…' }))
  expect(await screen.findByRole('alert')).toHaveTextContent('already open')
})

test('lists launches with their folder', async () => {
  start(base)
  expect(await screen.findByText('Sync to…')).toBeVisible()
  expect(screen.getByText('D:\\video\\assets')).toBeVisible()
})

test('formats sizes', () => {
  expect([0, 1023, 1536, 18 * 1024 ** 3].map(formatBytes)).toEqual(['0 byte', '1,023 byte', '1.5 kB', '18 GB'])
})
