import en from '../../../internal/i18n/en.json'
import type { Bridge, DeepItem, Disk, Kind, Entry, Result, Rule, Run, Settings, State, Unit } from './types'

// Dữ liệu giả cho chế độ dev. Tham số ?case= chọn trạng thái: empty, corrupt, off, admin, slow, error, failed, behind, noaccess. Thêm ?lang=en, ?os=mac, ?disks=1..9.
export function mock(): Bridge {
  const kind = new URLSearchParams(location.search).get('case') ?? ''
  const q = new URLSearchParams(location.search), mac = q.get('os') === 'mac', C = mac ? '/' : 'C:\\'
  const GB = 1024 ** 3, MB = 1024 ** 2
  const def: [string, string, Rule['cadence'], number, Partial<Result & Rule>?][] = [
    ['user-temp', 'File tạm cũ', 'daily', 1.54 * GB], ['app-logs', 'Nhật ký cũ của ứng dụng', 'daily', 84 * MB], ['win-temp', 'File tạm của Windows', 'daily', 120 * MB, { admin: true }],
    ['chrome', 'Cache Chrome', 'weekly', 1.32 * GB, { blockedBy: 'Chrome' }], ['cursor', 'Cache Cursor', 'weekly', 412 * MB, { blockedBy: 'Cursor' }],
    ['zalo', 'Cache Zalo', 'weekly', 226 * MB], ['rdp', 'Cache Remote Desktop', 'weekly', 295 * MB], ['brave', 'Cache Brave', 'weekly', 0],
    ['shader', 'Cache đồ hoạ', 'monthly', 610 * MB], ['js-cache', 'Gói JavaScript đã tải', 'monthly', 960 * MB, { dev: true }], ['go-build', 'File biên dịch tạm của Go', 'monthly', 0, { dev: true }],
    ['old-versions', 'Phiên bản cũ của ứng dụng', 'monthly', 1.9 * GB, { level: 'review' }], ['node-modules', 'Thư viện của dự án JavaScript cũ', 'monthly', 7.7 * GB, { level: 'review', dev: true }], ['recycle', 'Thùng rác quá 30 ngày', 'monthly', 2.2 * GB, { level: 'review' }],
    ['cargo-target', 'Bản build Rust cũ', 'monthly', 5.4 * GB, { level: 'review', dev: true }],
  ]
  const rules: Rule[] = def.map(([id, name, cadence, , x]) => ({ id, name, cadence, level: x?.level ?? 'safe', admin: !!x?.admin, dev: !!x?.dev, ageDays: 3, kind: '',
    what: 'File ứng dụng để lại trong thư mục Temp và đã nhiều ngày không dùng tới.', effect: 'Không ảnh hưởng gì. Thư mục nào có dù chỉ một file mới thì được giữ nguyên.' }))
  const deepDef: [string, Kind, string, string][] = [
    ['d-rust', 'build', 'Bản build Rust', 'Lần build kế tiếp phải làm lại từ đầu, có thể mất nhiều phút. Mã nguồn và file chạy đã build ra giữ nguyên.'], ['d-node', 'build', 'Thư viện JavaScript', 'Phải cài lại thư viện trước khi chạy dự án. Chỗ bạn tự sửa bên trong node_modules sẽ mất.'],
    ['d-setup', 'setup', 'Bộ cài', 'Phần mềm đã cài vẫn chạy bình thường. Muốn cài lại thì phải tải lại.'], ['d-old', 'setup', 'Bản phát hành cũ', 'Bản mới nhất giữ nguyên. Không quay lại được bản cũ nếu không build lại từ đúng mã nguồn đó.'],
    ['d-dup', 'dup', 'File trùng', 'Bản được giữ vẫn còn nguyên. Lối tắt hay ứng dụng đang trỏ tới bản bị xoá sẽ không tìm thấy nó nữa.'], ['d-zip', 'zip', 'File nén đã giải nén', 'Phần đã giải nén giữ nguyên.'],
    ['d-backup', 'backup', 'Bản sao lưu', 'Đây có thể là bản duy nhất còn giữ dữ liệu cũ. Hãy chắc rằng bản gốc còn dùng được, hoặc bạn còn một bản khác. Bản chia nhiều phần, hay bản nối tiếp chỉ ghi phần thay đổi, thì phải còn đủ cả bộ mới khôi phục được.'],
    ['d-big', 'big', 'File lớn để lâu', 'Đây có thể là phim, bản sao lưu hay ổ của máy ảo. Hãy mở vị trí để xem trước khi xoá.'], ['d-log', 'log', 'Nhật ký và bản ghi lỗi', 'Chỉ mất thông tin gỡ lỗi cũ.'],
    ['d-dcon', 'dev', 'Container Docker đã dừng', 'Mất những gì ghi bên trong container mà không nằm trong volume.'], ['d-dimg', 'dev', 'Image Docker', 'Lần dùng tới phải tải hoặc build lại. Image bạn tự build mà không còn Dockerfile thì không tạo lại được.'], ['d-dvol', 'dev', 'Volume Docker', 'Volume thường chứa cơ sở dữ liệu. Xoá là mất hẳn dữ liệu trong đó.'], ['d-dcache', 'dev', 'Build cache của Docker', 'Lần build image kế tiếp lâu hơn.'],
    ['d-simrun', 'dev', 'Hệ điều hành cho máy ảo iOS', 'Máy ảo dùng bản này không mở được cho tới khi bạn tải lại nó trong Xcode.'], ['d-simlog', 'dev', 'Nhật ký simulator', 'Chỉ mất nhật ký cũ. File được làm rỗng chứ không xoá, vì simulator luôn mở nó.'], ['d-avd', 'dev', 'Máy ảo Android', 'Mất ứng dụng và dữ liệu bên trong máy ảo. Tạo lại máy trống được trong Android Studio.'], ['d-sysimg', 'dev', 'Hệ điều hành cho máy ảo Android', 'Muốn dùng lại phải tải lại trong SDK Manager.'],
  ]
  const deepRules: Rule[] = deepDef.map(([id, k, name, effect]) => ({ id, name, kind: k, cadence: 'monthly', level: 'review', admin: false, dev: false, ageDays: 0, what: '', effect }))
  const slash = (p: string) => (mac ? p.replace(/^\w:/, '/Users/mai').replaceAll('\\', '/') : p)
  const dig = (rule: string, path: string, mb: number, days: number, x: Partial<DeepItem> = {}): DeepItem => { path = slash(path); return { id: rule + '|' + path, rule, kind: deepDef.find((d) => d[0] === rule)![1], name: x.dir ? path.split(/[\\/]/).at(-2)! : path.split(/[\\/]/).pop()!, path, bytes: mb * MB, files: 1, count: 1, newest: new Date(Date.now() - days * 864e5).toISOString(), dir: false, drives: { [C]: mb * MB }, newer: '', where: '', group: '', keep: false, pick: false, backup: false, locked: false, note: '', needs: null, inside: '', loose: false, blocked: '', ...x } }
  const tool = (rule: string, name: string, mb: number, days: number, x: Partial<DeepItem> = {}) => dig(rule, '', mb, days, { id: rule + '|' + name, name, ...x })
  let found: DeepItem[] = kind === 'empty' ? [] : [
    dig('d-rust', 'E:\\code\\hub-proxy\\target', 9577, 1, { dir: true, count: 4 }), dig('d-rust', 'D:\\code\\may-tinh-bang\\target', 6210, 94, { dir: true, count: 8, blocked: 'Cargo đang mở' }), dig('d-node', 'E:\\code\\cua-hang\\web\\node_modules', 542, 136, { dir: true }), dig('d-node', 'D:\\hoc\\react-co-ban\\node_modules', 377, 480, { dir: true }),
    dig('d-setup', 'D:\\Downloads\\game\\Game_Full_1595.exe', 14426, 125, { count: 32 }), dig('d-setup', 'C:\\Users\\Mai\\Downloads\\ChromeSetup.exe', 11, 210), ...['1.0.5', '1.0.4', '1.0.3'].map((v) => dig('d-old', `E:\\code\\cua-hang\\dist\\CuaHang-${v}-x64.zip`, 158, 40, { newer: '1.0.6', pick: true })),
    ...[['C:\\Users\\Mai\\Pictures\\Đà Lạt\\IMG_2041.mov', 1], ['C:\\Users\\Mai\\Downloads\\IMG_2041 (1).mov', 0], ['D:\\Ảnh\\2025\\IMG_2041.mov', 0]].map(([p, k]) => dig('d-dup', p as string, 812, 300, { group: 'a1', keep: !!k, pick: (p as string).includes('Downloads') })),
    ...[['D:\\Backup\\luan-van.pdf', 1], ['C:\\Users\\Mai\\Documents\\luan-van.pdf', 0]].map(([p, k]) => dig('d-dup', p as string, 24, 700, { group: 'b2', keep: !!k, backup: !!k })),
    dig('d-zip', 'C:\\Users\\Mai\\Downloads\\tai-lieu-hop.zip', 640, 61, { where: slash('C:\\Users\\Mai\\Downloads\\tai-lieu-hop'), pick: true }), dig('d-big', 'E:\\VM\\ubuntu-22.vhdx', 38200, 420), dig('d-log', 'C:\\Users\\Mai\\.local\\share\\agent\\log\\2026-07-04.log', 50, 180),
    dig('d-backup', 'D:\\Backup\\May cu', 8420, 200, { dir: true, name: 'May cu', files: 18230 }), dig('d-backup', 'C:\\Users\\Mai\\.app-backups\\app-home-20261227.tgz', 1599, 5), ...[['20261214', 18], ['20261021', 72], ['20260903', 120]].map(([d, n], i) => dig('d-backup', `E:\\web\\cua-hang.sql-${d}.gz`, 420 - i * 9, n as number, i ? { newer: 'cua-hang.sql-20261214.gz' } : {})),
    dig('d-backup', 'C:\\Users\\Mai\\.agent\\profiles\\desktop.bak-20261008', 71, 85, { dir: true, name: 'desktop.bak-20261008', files: 640, note: 'Nằm trong .agent, thường là thư mục riêng của một công cụ. Công cụ đó có thể cần bản này để khôi phục.' }), dig('d-setup', 'D:\\Backup\\May cu\\OfficeSetup.exe', 610, 900, { inside: 'd-backup|' + slash('D:\\Backup\\May cu') }),
    tool('d-dcon', 'cua-hang-db-1', 210, 64, { note: 'Dự án cua-hang' }), tool('d-dimg', 'postgres:16', 1480, 64, { note: 'Xoá kèm 1 container đã dừng', needs: ['d-dcon|cua-hang-db-1'] }), tool('d-dimg', '4f2a9c01be77', 2140, 48, { note: 'Không còn tên, thường là bản build đã bị thay', pick: true }), tool('d-dimg', 'node:22-bookworm', 1120, 31, { note: 'Không còn container nào. Docker không ghi lại những lần chạy bằng --rm' }),
    tool('d-dvol', 'cua-hang_pgdata', 3900, 64, { note: 'Dự án cua-hang. Xoá kèm 1 container đã dừng', needs: ['d-dcon|cua-hang-db-1'] }), tool('d-dcache', 'Build cache', 11200, 22, { pick: true }),
    dig('d-avd', 'C:\\Users\\Mai\\.android\\avd\\Pixel_9.avd', 9300, 15, { name: 'Pixel 9' }), dig('d-sysimg', 'C:\\Users\\Mai\\AppData\\Local\\Android\\Sdk\\system-images\\android-35\\google_apis\\x86_64', 4100, 15, { name: 'android-35 google_apis x86_64', note: 'Xoá kèm 1 máy ảo đang dùng nó', needs: ['d-avd|' + slash('C:\\Users\\Mai\\.android\\avd\\Pixel_9.avd')] }),
    ...(mac ? [dig('d-simlog', 'C:\\Users\\Mai\\Library\\Logs\\CoreSimulator\\CoreSimulator.log', 23200, 0, { pick: true }), tool('d-simrun', 'iOS 26.5', 8494, 15, { pick: true })] : []),
    ...(kind === 'many' ? Array.from({ length: 900 }, (_, i) => dig('d-setup', `D:\\kho\\bo-cai-co-ten-rat-la-dai-de-thu-xem-co-tran-khong-${i}\\ung-dung-van-phong-setup-${i}.exe`, 90 - i / 12, i)) : []),
  ]
  const settings: Settings = { version: 1, tempAgeDays: 3, theme: 'system', language: q.get('lang') === 'en' ? 'en' : 'vi', drivesOff: [], exclusions: [], autoOff: [], unpicked: [], askSafe: true, keepLost: false,
    schedule: { daily: { enabled: true, time: '12:30' }, weekly: { enabled: false, time: '12:45', weekday: 1 }, monthly: { enabled: false, time: '13:00', day: 1 }, onlyBelowGB: 0, notify: true } }
  const all: [string, string, number, number][] = [[C, '', 187.8, 31], ['D:\\', 'Dữ liệu', 50, 12.4], ['E:\\', 'Game và dự án', 477, 322], ['F:\\', 'USB SSD', 931, 610], ['G:\\', '', 120, 80], ['H:\\', 'Backup', 3700, 900]]
  let disks: Disk[] = all.slice(0, Number(q.get('disks') ?? 3)).map(([root, label, total, free], i) => {
    const r = mac && i ? `/Volumes/${label || 'Ngoài'}/` : root
    return { root: r, drive: mac ? (i ? r.split('/')[2]! : 'Macintosh HD') : r.slice(0, 2), label: mac ? '' : label, total: total * GB, free: free * GB, system: !i, on: kind !== 'off' }
  })
  const split = (id: string, b: number): Record<string, number> => id === 'node-modules' && disks[2] ? { [disks[1]!.root]: b * 0.2, [disks[2].root]: b * 0.8 } : id === 'recycle' && disks[1] ? { [disks[0]!.root]: b * 0.6, [disks[1].root]: b * 0.4 } : { [disks[0]!.root]: b }
  let history: Run[] = kind === 'failed' ? [{ id: '20261230-123000', trigger: 'daily', started: new Date(Date.now() - 864e5).toISOString(), seconds: 0, bytes: 0, trashed: 0, count: 0, skipped: 0, cancelled: false, failed: true, note: 'Lịch không dọn được. File cài đặt bị hỏng.', items: [], hasLog: false }] : []
  let results: Result[] = []
  let stop = false
  const subs: Record<string, ((d: any) => void)[]> = {}
  const emit = (n: string, d: unknown) => subs[n]?.forEach((f) => f(d))
  const sleep = (ms: number) => new Promise((r) => setTimeout(r, ms))
  const clone = <T>(x: T): T => JSON.parse(JSON.stringify(x))
  const gone = new Set<string>()
  const tr = (s: string) => (en as Record<string, string>)[s] ?? s
  let broken = kind === 'corrupt'
  const stamp = () => String(history.length)
  const later = (f: () => void) => setTimeout(f, 5000)
  if (kind === 'behind') later(() => { gone.add('user-temp'); history = [{ id: 'x', trigger: 'daily', started: new Date().toISOString(), seconds: 1, bytes: 1.54 * GB, trashed: 0, count: 9, skipped: 0, cancelled: false, failed: false, note: '', items: [], hasLog: false }, ...history] })
  const info = () => clone({ settings, states: (['daily', 'weekly', 'monthly'] as const).map((c) => ({ cadence: c, registered: settings.schedule[c].enabled, stale: false, next: settings.schedule[c].enabled ? new Date(Date.now() + 6e7).toISOString() : null })) })
  return {
    on: (n, cb) => void (subs[n] ??= []).push(cb),
    api: {
      GetState: async () => clone<State>({ version: '1.3.0', home: 'https://example.com/cleanall', os: mac ? 'macOS' : 'Windows', language: settings.language === 'en' ? 'en' : 'vi', unit: mac ? 1000 : 1024, access: kind !== 'noaccess', disks, settings, settingsError: broken ? 'Không đọc được file cài đặt. Hãy đặt lại cài đặt rồi thử lại.' : '', rules: rules.map((r) => settings.language === 'en' ? { ...r, name: tr(r.name), what: tr(r.what), effect: tr(r.effect) } : r), deepRules: deepRules.map((r) => settings.language === 'en' ? { ...r, name: tr(r.name), effect: tr(r.effect) } : r), elevated: kind === 'admin', sandbox: false, dataDir: 'C:\\Users\\thu\\AppData\\Local\\CleanAll' }),
      StartScan: async () => {
        stop = false
        void (async () => {
          results = []
          for (const [id, , , bytes, x] of def) {
            await sleep(kind === 'slow' ? 1500 : 60)
            if (stop) return emit('scan:done', { scanId: '', seconds: 1, error: 'Đã dừng quét.', stale: false, stamp: stamp() })
            const kept = id === 'zalo' && settings.exclusions.length > 0, b = kind === 'empty' || kind === 'off' || gone.has(id) || kept ? 0 : bytes
            const r: Result = { id, needsAccess: false, drives: b ? split(id, b) : {}, bytes: b, count: b ? Math.ceil(b / 5e6) : 0, blockedBy: x?.blockedBy ?? '', needsAdmin: !!x?.admin && kind !== 'admin', partial: id === 'rdp', fresh: id === 'user-temp' ? 214 : 0, kept: kept ? 1 : 0, keptBytes: kept ? bytes : 0 }
            results.push(r); emit('scan:item', r)
          }
          emit('scan:done', { scanId: 's' + Date.now(), seconds: 2.1, error: '', stale: false, stamp: stamp() })
        })()
      },
      CancelJob: async () => { stop = true },
      GetUnits: async (id) => {
        const r = results.find((x) => x.id === id)
        const units: Unit[] = Array.from({ length: Math.min(200, r?.count ?? 0) }, (_, i) => ({ path: q.has('long') ? `C:\\Users\\thu\\AppData\\Local\\Temp\\${id}-thu-muc-rat-dai-de-thu-${i}\\hub.tar.gz` : `C:\\Users\\Mai\\AppData\\Local\\Temp\\${['Setup-8841', 'video-export', 'pdf-preview', 'update-cache', 'print-spool'][i % 5]}${i > 4 ? `-${i}` : ''}`, name: id === 'shader' ? ['Dota 2', 'Counter-Strike 2', 'Hades II'][i % 3]! : '', label: '', bytes: (r!.bytes / 2) / 2 ** i, files: 1 + i, newest: new Date(Date.now() - 9e8).toISOString(), dir: i % 2 === 0 }))
        return { units, total: r?.count ?? 0 }
      },
      StartClean: async (_s, ids) => {
        if (kind === 'error') throw new Error('Kết quả quét đã cũ. Hãy quét lại rồi dọn.')
        stop = false
        void (async () => {
          const rs = results.filter((r) => ids.includes(r.id)), total = rs.reduce((a, r) => a + r.bytes, 0)
          let done = 0
          const items = []
          for (const r of rs) {
            for (let i = 1; i <= 8 && !stop; i++) { await sleep(kind === 'slow' ? 400 : 70); emit('clean:progress', { id: r.id, bytes: done + (r.bytes * i) / 8, processed: done + (r.bytes * i) / 8, total }) }
            if (stop) break
            done += r.bytes; gone.add(r.id); items.push({ id: r.id, bytes: r.bytes, trashed: 0, count: r.count, skipped: r.id === 'user-temp' ? 3 : 0, reason: r.id === 'user-temp' ? 'đang được dùng' : '' })
          }
          const drives: Record<string, number> = {}
          for (const x of items) for (const [d, n] of Object.entries(split(x.id, x.bytes))) drives[d] = (drives[d] ?? 0) + n
          disks = disks.map((d) => ({ ...d, free: d.free + (drives[d.root] ?? 0) }))
          const run: Run = { id: '20261231-1900' + String(10 + history.length), trigger: 'manual', started: new Date().toISOString(), seconds: 4, bytes: done, trashed: 0, count: 100, skipped: 3, drives, cancelled: stop, failed: false, note: '', items, hasLog: true }
          history = [run, ...history]
          emit('clean:done', { run, disks, error: '' })
        })()
      },
      SaveSettings: async (p) => { Object.assign(settings, clone(p)); return clone(settings) },
      EditFolder: async (p, add) => { settings.exclusions = settings.exclusions.filter((x) => x !== p); if (add) settings.exclusions.push(p); return clone(settings) },
      SetDrive: async (root, on) => { disks = disks.map((d) => (d.root === root ? { ...d, on } : d)); return clone(settings) },
      OpenAccess: async () => {}, OpenHome: async () => {}, RevealUsage: async () => {},
      CancelUsage: async () => { stop = true },
      StartUsage: async (root) => {
        stop = false
        void (async () => {
          for (let i = 1; i <= 12; i++) { await sleep(kind === 'slow' ? 700 : 40); if (stop) return emit('usage:done', { root, seconds: 1, part: true, error: '' }); emit('usage:progress', { files: i * 41237, bytes: i * 11 * GB }) }
          emit('usage:done', { root, seconds: 41, part: false, error: '' })
        })()
      },
      StartDeep: async () => {
        stop = false
        void (async () => {
          for (let i = 1; i <= 16; i++) { await sleep(kind === 'slow' ? 900 : 40); if (stop) break; emit('deep:progress', { files: i * 51237, bytes: i * 18 * GB, comparing: i > 8, read: (i - 8) * GB, total: 8 * GB }) }
          emit('deep:done', { id: 'd1', items: clone(stop ? found.slice(0, 3) : found), seconds: 41, part: stop, files: 819792, bytes: 288 * GB, room: mac ? {} : { [C]: 4 * GB }, notes: kind === 'nodocker' ? ['Docker đang tắt nên chưa xem được image, container và volume. Dữ liệu của nó đang chiếm 127,8 GB. Hãy mở Docker rồi quét lại.'] : [] })
        })()
      },
      CancelDeep: async () => { stop = true }, RevealDeep: async () => {}, OpenTrash: async () => {},
      StartSweep: async (_id, ids, forever) => {
        stop = false
        void (async () => {
          const xs = found.filter((x) => ids.includes(x.id)), total = xs.reduce((a, x) => a + x.bytes, 0)
          let done = 0
          for (const x of xs) { await sleep(kind === 'slow' ? 1500 : 90); done += x.bytes; emit('sweep:progress', { id: x.rule, bytes: done, processed: done, total }) }
          const binned = (x: DeepItem) => x.kind !== 'build' && x.kind !== 'dev' && !forever, sum = (l: DeepItem[]) => l.reduce((a, x) => a + x.bytes, 0)
          found = found.filter((x) => !ids.includes(x.id)); found = found.filter((x) => !x.group || found.filter((y) => y.group === x.group).length > 1)
          const items = [...new Set(xs.map((x) => x.rule))].map((id) => { const l = xs.filter((x) => x.rule === id); return { id, bytes: sum(l.filter((x) => !binned(x))), trashed: sum(l.filter(binned)), count: l.length, skipped: id === 'd-rust' ? 1 : 0, reason: id === 'd-rust' ? 'đang được dùng' : '' } })
          const run: Run = { id: '20261231-2000' + String(10 + history.length), trigger: 'deep', started: new Date().toISOString(), seconds: 9, bytes: sum(xs.filter((x) => !binned(x))), trashed: sum(xs.filter(binned)), count: xs.length, skipped: items.filter((i) => i.skipped).length, cancelled: false, failed: false, note: '', items, hasLog: true }
          history = [run, ...history]
          emit('sweep:done', { run, disks, error: '', items: clone(found), room: {} })
        })()
      },
      GetUsage: async (path) => {
        const sep = mac ? '/' : '\\', names = ['Users', 'SteamLibrary', 'Docker', 'Program Files', 'Windows', 'cong_viec', 'phim-gia-dinh-2024.mkv', 'System Volume Information', 'tmp']
        const entries: Entry[] = names.map((name, i) => ({ path: path + (path.endsWith(sep) ? '' : sep) + name, name, bytes: (60 * GB) / 1.8 ** i, files: i === 6 ? 1 : 91234 >> i, dir: i !== 6, denied: i === 7, part: stop && i > 3 && i !== 6 }))
        return { path, part: stop, bytes: entries.reduce((a, e) => a + e.bytes, 0), files: 200000, denied: 12, entries, total: 240 }
      },
      GetBigFiles: async () => Array.from({ length: 100 }, (_, i) => ({ path: `C:\\Users\\thu\\AppData\\Local\\Docker\\wsl\\disk\\thu-muc-dai-${i}\\docker_data_${i}.vhdx`, name: `docker_data_${i}.vhdx`, bytes: (30 * GB) / 1.1 ** i, files: 1, dir: false, denied: false, part: false })),
      ResetSettings: async () => { broken = false; settings.keepLost = true; settings.schedule.daily.enabled = false; settings.exclusions = ['D:\\Ảnh cưới']; return clone(settings) },
      Stamp: async () => stamp(), OpenBroken: async () => {},
      Exclude: async (p) => {
        settings.exclusions.push(p)
        const r = results.find((x) => x.id === 'zalo')
        if (r && p.includes('zalo')) { Object.assign(r, { kept: 1, keptBytes: r.bytes, bytes: 0, count: 0 }); emit('scan:item', clone(r)) }
        return clone(settings)
      },
      GetSchedule: async () => info(),
      SaveSchedule: async (s, off) => { await sleep(300); if (kind === 'error') throw new Error('Windows không nhận lịch này nên lịch cũ được giữ nguyên.'); settings.schedule = clone(s); settings.autoOff = clone(off); return info() },
      GetHistory: async () => clone(history),
      OpenLog: async () => {}, Reveal: async () => {}, PickFolder: async () => 'D:\\Du an', RelaunchElevated: async () => {},
    },
  }
}
