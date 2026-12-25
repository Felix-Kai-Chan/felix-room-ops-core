// Records a real browser UI demo as PNG frames. Run with backend :10000 and
// `npm run dev` (or preview) on :5175, then:
//
//   npm run demo:record
//   go run ./tools/pngtogif -dir docs/demo/ui-frames -out docs/demo/ui-demo.gif
import { chromium } from 'playwright'
import { mkdir, rm } from 'node:fs/promises'

const base = process.env.DEMO_BASE ?? 'http://127.0.0.1:5175'
const dir = process.env.FRAME_DIR ?? '../docs/demo/ui-frames'
await rm(dir, { recursive: true, force: true })
await mkdir(dir, { recursive: true })

const browser = await chromium.launch()
const page = await browser.newPage({ viewport: { width: 1440, height: 900 }, deviceScaleFactor: 1 })
let n = 0
const snap = async (name) => {
  n += 1
  await page.screenshot({ path: `${dir}/${String(n).padStart(2, '0')}-${name}.png`, fullPage: false })
}

await page.goto(base, { waitUntil: 'networkidle' })
await page.getByRole('button', { name: /创建演示房间/ }).waitFor()
await snap('landing')
await page.getByRole('button', { name: /创建演示房间/ }).click()
await page.getByRole('button', { name: /创建并连接/ }).click()
await page.waitForTimeout(2500)
await snap('room')

await page.getByRole('button', { name: /运行 Agent/ }).click()
await page.getByRole('button', { name: /Approve & Execute/ }).waitFor({ timeout: 10000 })
await page.waitForTimeout(500)
await snap('dry-run-draft')
await page.getByRole('button', { name: /Approve & Execute/ }).click()
await page.waitForTimeout(1500)
await snap('approved')

await page.getByRole('button', { name: '模拟断线' }).click()
await page.waitForTimeout(500)
await snap('disconnected')
const reconnect = page.getByRole('button', { name: /重连并补发|重新连接/ })
if (await reconnect.count()) {
  await reconnect.first().click()
  await page.waitForTimeout(1500)
  await snap('reconnected')
}

await browser.close()
console.log(`frames written to ${dir}`)
