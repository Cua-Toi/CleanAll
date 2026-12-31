import { expect, test, vi } from 'vitest'

// Bỏ chọn nhiều ô liền nhau trong lúc lần lưu đầu chưa xong: không ô nào được mất, vì lịch cũng nghe theo danh sách này.
const saves: string[][] = []
const settings = { unpicked: [] as string[], drivesOff: [], exclusions: [], keepLost: false, askSafe: true }
vi.mock('./bridge', () => ({ message: String, connect: async () => ({ on: () => {}, api: {
  SaveSettings: async (p: any) => { await new Promise((r) => setTimeout(r, 30)); Object.assign(settings, p); if (p.unpicked) saves.push(p.unpicked); return structuredClone(settings) },
  GetState: async () => ({ settings: structuredClone(settings), rules: ['a', 'b', 'c'].map((id) => ({ id, level: 'safe' })), disks: [], settingsError: '', language: 'vi' }),
  StartScan: async () => {},
} }) }))

test('bỏ chọn liên tiếp', async () => {
  vi.stubGlobal('document', { documentElement: {} }); vi.stubGlobal('addEventListener', () => {})
  const { store } = await import('./store.svelte')
  await store.init()
  const [a, b, c] = store.info!.rules
  void store.pick([a!], false)
  await new Promise((r) => setTimeout(r, 5))
  void store.pick([b!], false); void store.saveSettings({ askSafe: false })
  await new Promise((r) => setTimeout(r, 40))
  await store.pick([c!], false)
  expect(settings.unpicked).toEqual(['a', 'b', 'c'])
  expect(store.info!.settings.unpicked).toEqual(['a', 'b', 'c'])
  await store.pick([a!, c!], true)
  expect(settings.unpicked).toEqual(['b'])
})

test('xem thử một lịch rồi rời trang thì lựa chọn cũ trở lại', async () => {
  const { store } = await import('./store.svelte')
  Object.assign(store.picked, { a: true, b: false, c: true })
  store.only(['b'])
  expect(store.page).toBe('clean')
  expect({ ...store.picked }).toEqual({ a: false, b: true, c: false })
  store.only(['a']) // xem lịch thứ hai vẫn nhớ lựa chọn đầu
  store.go('schedule')
  expect({ ...store.picked }).toEqual({ a: true, b: false, c: true })
})
