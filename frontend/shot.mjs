// Chụp giao diện ở chế độ dev (dữ liệu giả). node frontend/shot.mjs <tên> <url-query> <rộng>x<cao> <light|dark> [js chạy trước khi chụp]
import { chromium } from 'playwright-core'
const jobs = JSON.parse(process.argv[2])
const b = await chromium.launch({ channel: 'msedge' })
await Promise.all(jobs.map(async ([name, q, size, scheme, steps = []]) => {
  const [width, height] = size.split('x').map(Number)
  const p = await b.newPage({ viewport: { width, height }, colorScheme: scheme })
  p.setDefaultTimeout(4000); p.on('pageerror', (e) => console.log(name, 'LỖI', e.message)); p.on('console', (m) => m.type() === 'error' && console.log(name, m.text()))
  await p.goto('http://localhost:5199/' + q); await p.waitForTimeout(1600)
  for (const s of steps) { if (typeof s === 'number') await p.waitForTimeout(s); else { const d = p.locator('dialog[open]'), at = (await d.count()) ? d : p; await at.getByRole(s[0], { name: s[1], exact: s[2] ?? false }).first().click() } }
  await p.waitForTimeout(250); await p.screenshot({ path: `../shots/${name}.png` })
  const over = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth); if (over > 0) console.log(name, 'tràn ngang', over)
}))
await b.close()
