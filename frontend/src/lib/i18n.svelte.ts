import en from '../../../internal/i18n/en.json'

const env = $state({ lang: 'vi' as 'vi' | 'en', os: 'Windows', unit: 1024 })
export const locale = env

const dict = en as Record<string, string>
/** Dịch một câu rồi thay {tên} bằng giá trị. {n:item|items} chọn số ít hay số nhiều theo n. */
export function t(key: string, vals: Record<string, string | number> = {}): string {
  const s = env.lang === 'en' ? (dict[key] ?? key).replaceAll('Recycle Bin', env.os === 'macOS' ? 'Trash' : 'Recycle Bin') : key
  return s.replace(/\{(\w+):([^{}|]*)\|([^{}|]*)\}/g, (_, k, one, many) => (String(vals[k]) === '1' ? one : many)).replace(/\{(\w+)\}/g, (m, k) => (k in vals ? String(vals[k]) : m))
}
