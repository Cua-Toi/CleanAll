import { t } from './i18n.svelte'
import type { Api, Bridge } from './types'

const service = 'cleanall/internal/service.App.'

async function wails(): Promise<Bridge> {
  const { Call, Events } = await import('@wailsio/runtime')
  const api = new Proxy({} as Api, {
    get: (_, name) => typeof name !== 'string' || name === 'then' ? undefined : (...args: unknown[]) => Call.ByName(service + name, ...args),
  })
  return { api, on: (name, cb) => void Events.On(name, (e: { data: unknown }) => cb(e.data)) }
}

export async function connect(): Promise<Bridge> {
  if (import.meta.env.DEV && !(window as any).chrome?.webview && !(window as any).webkit?.messageHandlers?.external) return (await import('./mock')).mock()
  return wails()
}

/** Lấy câu lỗi viết cho người dùng ra khỏi lớp vỏ của Wails. */
export function message(e: unknown): string {
  let m = e instanceof Error ? e.message : String(e)
  try { const j = JSON.parse(m); if (typeof j?.message === 'string') m = j.message } catch { /* không phải JSON */ }
  return m || t('Có lỗi không rõ nguyên nhân.')
}
