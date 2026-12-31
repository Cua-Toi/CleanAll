import { locale, t } from './i18n.svelte'
import type { Cadence, Disk, Result, Rule } from './types'

const made = new Map<string, Intl.NumberFormat>()
function nf(d: number) {
  const k = locale.lang + d
  if (!made.has(k)) made.set(k, new Intl.NumberFormat(locale.lang === 'en' ? 'en-US' : 'vi-VN', { minimumFractionDigits: d, maximumFractionDigits: d }))
  return made.get(k)!
}

/** Dung lượng như trình quản lý file của hệ điều hành: Windows tính 1 GB = 1024 MB, macOS tính 1000 MB. */
export function size(b: number, exact = false): string {
  const KB = locale.unit, MB = KB * KB, GB = MB * KB, top = KB - 0.5
  if (b >= top * MB) return nf(b >= 99.95 * GB && !exact ? 0 : 1).format(b / GB) + ' GB'
  if (b >= top * KB) return nf(b >= 9.95 * MB ? 0 : 1).format(b / MB) + ' MB'
  if (b >= KB) return nf(0).format(b / KB) + ' KB'
  return b > 0 ? t('dưới 1 KB') : '0 MB'
}
export const num = (n: number) => nf(0).format(n)

export const cadenceName = (c: Cadence) => t({ daily: /*t*/ 'Hàng ngày', weekly: /*t*/ 'Hàng tuần', monthly: /*t*/ 'Hàng tháng' }[c])
export const cadences: Cadence[] = ['daily', 'weekly', 'monthly']
const weekdays = [/*t*/ 'Chủ nhật', /*t*/ 'Thứ Hai', /*t*/ 'Thứ Ba', /*t*/ 'Thứ Tư', /*t*/ 'Thứ Năm', /*t*/ 'Thứ Sáu', /*t*/ 'Thứ Bảy']
export const weekday = (d: number) => t(weekdays[d]!)

const pad = (n: number) => String(n).padStart(2, '0')
export function when(iso: string, now = new Date()): string {
  const d = new Date(iso)
  const time = `${pad(d.getHours())}:${pad(d.getMinutes())}`
  const day = (x: Date) => Date.UTC(x.getFullYear(), x.getMonth(), x.getDate()) / 864e5
  const diff = day(d) - day(now)
  if (diff === 0) return t('hôm nay lúc {time}', { time })
  if (diff === 1) return t('ngày mai lúc {time}', { time })
  if (diff === -1) return t('hôm qua lúc {time}', { time })
  const same = d.getFullYear() === now.getFullYear()
  const date = locale.lang === 'en' ? d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', year: same ? undefined : 'numeric' }) : `${d.getDate()}/${d.getMonth() + 1}${same ? '' : `/${d.getFullYear()}`}`
  return t('{weekday} {date} lúc {time}', { weekday: weekday(d.getDay()), date, time })
}
export const cap = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)

export function days(n: number): string { return n >= 1 ? t('{n} ngày', { n: num(n) }) : t('{n} giờ', { n: num(n * 24) }) }

/** Lần cuối thay đổi, tính đến giờ. */
export function ago(iso: string, now = Date.now()): string {
  const n = Math.floor((now - +new Date(iso)) / 864e5)
  if (n < 1) return t('trong hôm nay')
  if (n < 60) return t('{n} ngày trước', { n: num(n) })
  return n < 730 ? t('{n} tháng trước', { n: num(Math.floor(n / 30.4)) }) : t('{n} năm trước', { n: num(Math.floor(n / 365)) })
}

export function groupBy<T>(xs: T[], key: (x: T) => string): Map<string, T[]> {
  const out = new Map<string, T[]>()
  for (const x of xs) { const k = key(x), g = out.get(k); if (g) g.push(x); else out.set(k, [x]) }
  return out
}

/** Hai đường dẫn trùng nhau hoặc cái này nằm trong cái kia. */
export function touches(a: string, b: string): boolean {
  const s = sep(a), x = (a.endsWith(s) ? a : a + s).normalize('NFC').toLowerCase(), y = (b.endsWith(s) ? b : b + s).normalize('NFC').toLowerCase()
  return x.startsWith(y) || y.startsWith(x)
}

/** a là b hoặc chứa b. */
export function holds(a: string, b: string): boolean { return touches(a, b) && a.normalize('NFC').length <= b.normalize('NFC').length + 1 }

const sep = (p: string) => (p.includes('\\') ? '\\' : '/')
/** Rút gọn thư mục ở giữa, giữ phần đầu và phần cuối: C:\\…\\Local\\Temp\\ */
export function shortDir(p: string, max: number): string {
  if (p.length <= max) return p
  const s = sep(p), parts = p.split(s).filter(Boolean), head = (s === '/' ? s : '') + parts[0] + s + '…' + s
  let tail = ''
  for (let i = parts.length - 1; i > 0; i--) {
    if (tail && head.length + parts[i]!.length + 1 + tail.length > max) break
    tail = parts[i] + s + tail
  }
  return head + tail
}

/** Tách đường dẫn thành thư mục và tên file. */
export function splitPath(p: string): [string, string] {
  const i = p.lastIndexOf(sep(p))
  return i < 0 ? ['', p] : [p.slice(0, i + 1), p.slice(i + 1)]
}

/** Tên ổ để hiện, tra theo gốc mà backend dùng làm khoá. */
export const driveName = (disks: Disk[], root: string) => disks.find((d) => d.root === root)?.drive ?? (root.replace(/[\\/]+$/, '') || root)

export const cleanable = (r: Result | undefined): boolean => !!r && r.count > 0 && !r.blockedBy && !r.needsAdmin

/** Thứ tự hiển thị: theo nhịp, đồ của người lập trình nằm sau, rồi theo dung lượng giảm dần. */
export function ordered(rules: Rule[], res: Record<string, Result>): Rule[] {
  return cadences.flatMap((c) => rules.filter((r) => r.cadence === c && (res[r.id]?.count ?? 0) > 0).sort((a, b) => Number(a.dev) - Number(b.dev) || res[b.id]!.bytes - res[a.id]!.bytes))
}
