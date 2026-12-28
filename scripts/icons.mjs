// Makes every icon file from icon/icon.svg and icon/icon-small.svg, drawing
// them in headless Edge, which every Windows PC has.
//
//   npm run icons

import { spawnSync } from 'node:child_process'
import { copyFileSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { dirname, join } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const full = readFileSync(join(root, 'icon/icon.svg'), 'utf8')
const small = readFileSync(join(root, 'icon/icon-small.svg'), 'utf8')

/** The small icon with a badge, and a gap around it so that it stands out. The
    badge is where the amber pipe was, of which only specks would be left. */
function badged(shape, mark) {
  const inner = small.slice(small.indexOf('>') + 1, small.lastIndexOf('</svg>')).replace(/<path[^>]*#f59e0b[^>]*>/, '')
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 256 256">
    <mask id="gap"><rect width="256" height="256" fill="#fff" /><g fill="#000" stroke="#000" stroke-width="32" stroke-linejoin="round">${shape}</g></mask>
    <g mask="url(#gap)">${inner}</g>${mark}</svg>`
}

// The badges differ in shape as well as colour.
const circle = '<circle cx="194" cy="194" r="58" />'
const triangle = '<path d="M184 136L242 244H126Z" />'
const syncing = badged(circle, `<g fill="#22c55e">${circle}</g><path d="M194 226V170M170 190L194 164L218 190" fill="none" stroke="#fff" stroke-width="18" />`)
const attention = badged(triangle, `<g fill="#dc2626" stroke="#dc2626" stroke-width="16" stroke-linejoin="round">${triangle}</g><path d="M184 166V204M184 218V234" stroke="#fff" stroke-width="16" />`) // a whole pixel at 16

const exe = [16, 20, 24, 32, 40, 48, 64, 128, 256].map((size) => [size <= 32 ? small : full, size])
const tray = (svg) => [16, 20, 24, 32, 40, 48, 64].map((size) => [svg, size])
const icons = {
  'app/build/windows/icon.ico': exe,
  'app/internal/tray/icons/idle.ico': tray(small),
  'app/internal/tray/icons/syncing.ico': tray(syncing),
  'app/internal/tray/icons/attention.ico': tray(attention),
}
const pictures = { 'app/build/appicon.png': [full, 1024] }

/** Draws each [svg, size]; gives its PNG and its RGBA pixels. */
function draw(jobs) {
  const dir = mkdtempSync(join(tmpdir(), 'split-sink-icons-'))
  try {
    const page = join(dir, 'page.html')
    writeFileSync(page, `<!doctype html><meta charset="utf-8"><pre id="out"></pre><script type="module">
      const base64 = (bytes) => { let s = ''; for (const b of bytes) s += String.fromCharCode(b); return btoa(s) }
      const out = []
      for (const [svg, size] of ${JSON.stringify(jobs).replaceAll('<', '\\u003c')}) {
        const image = new Image()
        image.src = 'data:image/svg+xml,' + encodeURIComponent(svg.replace('<svg ', \`<svg width="\${size}" height="\${size}" \`))
        await image.decode()
        const canvas = Object.assign(document.createElement('canvas'), { width: size, height: size })
        const context = canvas.getContext('2d')
        context.drawImage(image, 0, 0, size, size)
        out.push({ png: canvas.toDataURL().split(',')[1], rgba: size <= 256 ? base64(context.getImageData(0, 0, size, size).data) : '' })
      }
      document.getElementById('out').textContent = 'START' + JSON.stringify(out) + 'END'
    </script>`)
    const edge = join(process.env['ProgramFiles(x86)'], 'Microsoft/Edge/Application/msedge.exe')
    const { stdout } = spawnSync(
      edge,
      ['--headless=new', '--disable-gpu', '--no-first-run', `--user-data-dir=${join(dir, 'edge')}`, '--virtual-time-budget=10000', '--dump-dom', pathToFileURL(page).href],
      { encoding: 'utf8', maxBuffer: 1 << 28 },
    )
    const found = /START(\[.*\])END/s.exec(stdout ?? '')
    if (!found) throw new Error('Edge drew nothing')
    return JSON.parse(found[1]).map(({ png, rgba }) => ({ png: Buffer.from(png, 'base64'), rgba: Buffer.from(rgba, 'base64') }))
  } finally {
    rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 })
  }
}

/** A 32-bit bitmap as an .ico holds it: bottom-up BGRA, then an unused mask. */
function bitmap(rgba, size) {
  const header = Buffer.alloc(40)
  header.writeUInt32LE(40, 0)
  header.writeInt32LE(size, 4)
  header.writeInt32LE(size * 2, 8)
  header.writeUInt16LE(1, 12)
  header.writeUInt16LE(32, 14)
  const pixels = Buffer.alloc(size * size * 4)
  for (let y = 0; y < size; y++) rgba.copy(pixels, (size - 1 - y) * size * 4, y * size * 4, (y + 1) * size * 4)
  for (let i = 0; i < pixels.length; i += 4) [pixels[i], pixels[i + 2]] = [pixels[i + 2], pixels[i]]
  return Buffer.concat([header, pixels, Buffer.alloc(Math.ceil(size / 32) * 4 * size)])
}

function ico(images) {
  const head = Buffer.alloc(6 + 16 * images.length)
  head.writeUInt16LE(1, 2)
  head.writeUInt16LE(images.length, 4)
  let offset = head.length
  images.forEach(({ size, data }, i) => {
    const at = 6 + 16 * i
    head[at] = head[at + 1] = size % 256 // 0 means 256
    head.writeUInt16LE(1, at + 4)
    head.writeUInt16LE(32, at + 6)
    head.writeUInt32LE(data.length, at + 8)
    head.writeUInt32LE(offset, at + 12)
    offset += data.length
  })
  return Buffer.concat([head, ...images.map(({ data }) => data)])
}

const drawn = draw([...Object.values(icons).flat(), ...Object.values(pictures)])
for (const [file, sizes] of Object.entries(icons)) {
  const images = sizes.map(([, size]) => {
    const { png, rgba } = drawn.shift()
    return { size, data: size === 256 ? png : bitmap(rgba, size) }
  })
  writeFileSync(join(root, file), ico(images))
}
for (const file of Object.keys(pictures)) writeFileSync(join(root, file), drawn.shift().png)
for (const dir of ['app/frontend/src/assets', 'website']) copyFileSync(join(root, 'icon/icon.svg'), join(root, dir, 'icon.svg'))
copyFileSync(join(root, 'icon/icon-small.svg'), join(root, 'website/icon-small.svg'))
console.log('Icons made')
