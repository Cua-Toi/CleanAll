import { expect, test } from 'vitest'
import { locale } from './i18n.svelte'
import { holds, shortDir, size, splitPath, when } from './format'

test('size', () => {
  expect(size(0)).toBe('0 MB')
  expect(size(500)).toBe('dưới 1 KB')
  expect(size(1.5 * 1024 ** 2)).toBe('1,5 MB')
  expect(size(1023.9 * 1024 ** 2)).toBe('1,0 GB')
  expect(size(4.24 * 1024 ** 3)).toBe('4,2 GB')
  expect(size(187.8 * 1024 ** 3)).toBe('188 GB')
  expect(size(187.8 * 1024 ** 3, true)).toBe('187,8 GB')
})
test('when', () => {
  const now = new Date(2026, 11, 31, 18, 0)
  expect(when(new Date(2027, 0, 1, 12, 30).toISOString(), now)).toBe('ngày mai lúc 12:30')
  expect(when(new Date(2026, 11, 28, 9, 5).toISOString(), now)).toBe('Thứ Hai 28/12 lúc 09:05')
  expect(when(new Date(2027, 0, 5, 9, 5).toISOString(), now)).toBe('Thứ Ba 5/1/2027 lúc 09:05')
})
test('shortDir', () => {
  expect(shortDir('C:\\a\\', 40)).toBe('C:\\a\\')
  expect(shortDir('C:\\Users\\thu\\AppData\\Local\\Temp\\', 22)).toBe('C:\\…\\Local\\Temp\\')
  expect(shortDir('C:\\a\\mot-ten-rat-dai-khong-the-cat\\', 10)).toBe('C:\\…\\mot-ten-rat-dai-khong-the-cat\\')
})
test('splitPath', () => expect(splitPath('C:\\a\\b.txt')).toEqual(['C:\\a\\', 'b.txt']))
test('macOS', () => {
  expect(splitPath('/Users/a/b.txt')).toEqual(['/Users/a/', 'b.txt'])
  expect(shortDir('/Users/thu/Library/Caches/Google/', 18)).toBe('/Users/…/Google/')
})
test('tiếng Anh, đơn vị của macOS', () => {
  Object.assign(locale, { lang: 'en', unit: 1000 })
  expect(size(1.5e6)).toBe('1.5 MB')
  expect(size(500)).toBe('under 1 KB')
  const now = new Date(2026, 11, 31, 18, 0)
  expect(when(new Date(2027, 0, 1, 12, 30).toISOString(), now)).toBe('tomorrow at 12:30')
  expect(when(new Date(2026, 11, 28, 9, 5).toISOString(), now)).toBe('Monday, Dec 28 at 09:05')
  Object.assign(locale, { lang: 'vi', unit: 1024 })
})
test('holds', () => {
  expect(holds('D:\\Backup', 'D:\\Backup')).toBe(true)
  expect(holds('D:\\', 'D:\\Backup')).toBe(true)
  expect(holds('D:\\Backup\\', 'D:\\backup')).toBe(true)
  expect(holds('D:\\Backup\\a', 'D:\\Backup')).toBe(false)
  expect(holds('D:\\Back', 'D:\\Backup')).toBe(false)
})
