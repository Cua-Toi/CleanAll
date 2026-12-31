import { connect, message } from './bridge'
import { cleanable, driveName, holds, ordered, size, touches } from './format'
import { locale, t } from './i18n.svelte'
import type { Api, CleanDone, DeepDone, DeepItem, DeepProgress, Disk, Patch, Progress, Result, Rule, Run, ScanDone, Schedule, Settings, State, SweepDone, UsageDone } from './types'

interface Notice { text: string; path?: string; undo?: () => void; before?: Notice | null }
const last = (p: string) => p.split(/[\\/]/).pop() || p
export type Page = 'clean' | 'deep' | 'usage' | 'schedule' | 'history' | 'settings'
let api: Api

class Store {
  page = $state<Page>('clean')
  info = $state<State | null>(null)
  results = $state<Record<string, Result>>({})
  picked = $state<Record<string, boolean>>({})
  current = $state<string | null>(null)
  job = $state<'' | 'scan' | 'clean'>('')
  scanId = $state('')
  stopping = $state(false)
  progress = $state<Progress | null>(null)
  cleaned = $state<Record<string, boolean>>({}) // ô đã dọn trong lượt đang chạy
  last = $state<Run | null>(null)
  before = $state<Record<string, number>>({}) // chỗ trống từng ổ ngay trước lượt dọn vừa rồi
  error = $state('')
  resuming = $state(false) // đang xoá nốt phần dở của lượt bị ngắt
  held = $state(false) // vừa bắt đầu việc: bỏ qua cú bấm thứ hai của một lần bấm đúp
  notice = $state<Notice | null>(null)
  back = $state(false) // vừa hoàn tác: đo lại xong thì trả con trỏ về mục đang xem
  fatal = $state('')
  private seen = '' // dấu lịch sử của lần quét gần nhất
  private scanAt = 0

  list = $derived(this.info ? ordered(this.info.rules, this.results) : [])
  chosen = $derived(this.list.filter((r) => this.picked[r.id] && cleanable(this.results[r.id])))
  chosenBytes = $derived(this.chosen.reduce((a, r) => a + this.results[r.id]!.bytes, 0))
  ready = $derived(this.list.filter((r) => cleanable(this.results[r.id])))
  safeBytes = $derived(this.sum(this.ready.filter((r) => r.level === 'safe')))
  reviewBytes = $derived(this.sum(this.ready.filter((r) => r.level === 'review')))
  waitBytes = $derived(this.sum(this.list.filter((r) => !cleanable(this.results[r.id]))))
  foundBytes = $derived(this.list.reduce((a, r) => a + this.results[r.id]!.bytes, 0))
  scanned = $derived(Object.keys(this.results).length)

  /** Các ổ đang được quét, ổ hệ thống đứng đầu. */
  drives = $derived((this.info?.disks ?? []).filter((d) => d.on))
  /** Tìm thấy gì ở mỗi ổ. Phần cần cân nhắc phải đứng riêng: nó có thể là thứ người dùng còn cần. */
  driveBytes = $derived.by(() => {
    const out: Record<string, { safe: number; review: number }> = {}
    for (const r of this.list) for (const [d, n] of Object.entries(this.results[r.id]!.drives ?? {})) (out[d] ??= { safe: 0, review: 0 })[r.level] += n
    return out
  })
  name(root: string) { return driveName(this.info!.disks, root) }
  /** Đổi giao diện theo trạng thái mới, gồm cả ngôn ngữ. */
  private adopt(s: State) {
    Object.assign(locale, { lang: s.language, os: s.os, unit: s.unit })
    document.documentElement.lang = s.language
    this.info = s
  }

  // Trang Xem ổ đĩa. Kết quả nằm ở backend, ở đây chỉ nhớ đang xem ổ nào.
  looking = $state('') // ổ đang đo
  looked = $state({ files: 0, bytes: 0 })
  viewed = $state('') // ổ đã đo xong
  viewPart = $state(false) // bị dừng giữa chừng nên số còn thiếu
  lookError = $state('')
  async look(d: Disk) {
    if (this.looking) return
    this.looking = d.root; this.looked = { files: 0, bytes: 0 }; this.viewed = ''; this.lookError = ''
    try { await api.StartUsage(d.root) } catch (e) { this.looking = ''; this.lookError = message(e) }
  }

  // Trang Quét sâu.
  deep = $state<DeepDone | null>(null)
  digging = $state<DeepProgress | null>(null) // đang quét
  digError = $state('')
  deepPicked = $state<Record<string, boolean>>({})
  along: Record<string, boolean> = {} // được chọn chỉ vì thứ khác cần, nên bỏ thứ đó thì cũng bỏ theo
  sweeping = $state<Progress | null>(null) // đang dọn
  swept = $state<Run | null>(null)
  dugPercent = $derived(this.digging?.total ? Math.min(99, Math.round((this.digging.read / this.digging.total) * 100)) : 0)
  sweepPercent = $derived(this.sweeping ? Math.round((this.sweeping.processed / (this.sweeping.total || 1)) * 100) : 0)
  /** Danh sách giữ lại có thể vừa đổi: file trùng thì vẫn hiện để biết bản nào được giữ, còn lại thì ẩn. */
  dug = $derived.by(() => {
    const kept = this.info?.settings.exclusions ?? [], held = (x: DeepItem) => x.locked || !!x.path && kept.some((k) => x.loose ? holds(k, x.path) : touches(k, x.path))
    const all = (this.deep?.items ?? []).filter((x) => x.group || !held(x)).map((x) => ({ ...x, locked: held(x) }))
    const ids = new Set(all.map((x) => x.id)) // thứ phải đi cùng đã được giữ lại thì thứ này cũng không xoá được
    for (const x of all) if (!ids.has(x.inside)) x.inside = ''
    return all.filter((x) => (!x.group || all.some((y) => y.group === x.group && !y.locked)) && (x.needs ?? []).every((n) => ids.has(n)))
  })
  deepChosen = $derived(this.dug.filter((x) => this.deepPicked[x.id] && !x.locked))
  async dig() {
    if (this.digging || this.sweeping || this.job === 'clean') return
    this.hold()
    this.digging = { files: 0, bytes: 0, comparing: false, read: 0, total: 0 }; this.digError = ''; this.swept = null; this.notice = null
    try { await api.StartDeep(); this.deep = null; this.deepPicked = {}; this.along = {} } catch (e) { this.digging = null; this.digError = message(e) }
  }
  async sweep(forever: boolean) {
    if (this.job || this.sweeping || !this.deep || !this.deepChosen.length) return
    this.hold()
    this.notice = null; this.error = ''; this.swept = null; this.stopping = false
    this.sweeping = { id: '', bytes: 0, processed: 0, total: 1 }
    try { await api.StartSweep(this.deep.id, this.deepChosen.map((x) => x.id), forever) } catch (e) { this.sweeping = null; this.error = message(e) }
  }
  private async sweepDone(d: SweepDone) {
    this.sweeping = null; this.stopping = false; this.deepPicked = {}; this.along = {}
    if (this.info && d.disks) this.info.disks = d.disks
    if (this.deep) { this.deep.items = d.items; this.deep.room = d.room }
    if (!d.error) { this.swept = d.run; this.runs++ }
    this.last = null
    await this.scan() // trang Dọn dẹp cũng phải đo lại: hai trang có thể cùng thấy một bản build
    if (d.error) this.error = d.error
  }

  private sum(rs: Rule[]) { return rs.reduce((a, r) => a + this.results[r.id]!.bytes, 0) }

  async init() {
    try {
      const b = await connect()
      api = b.api
      b.on('scan:resume', () => (this.resuming = true))
      b.on('scan:item', (r: Result) => this.item(r))
      b.on('scan:done', (d: ScanDone) => { this.job = ''; this.stopping = false; this.resuming = false; this.scanId = d.scanId; this.seen = d.stamp
        if (d.stale || this.stale) { this.stale = false; void this.scan() } else this.preselect()
      })
      b.on('clean:progress', (p: Progress) => {
        if (this.progress && this.progress.id !== p.id) this.cleaned[this.progress.id] = true
        this.progress = p
      })
      b.on('clean:done', (d: CleanDone) => void this.done(d))
      b.on('menu', (id: string) => { if (id !== 'rescan') this.go(id as Page); else if (!document.querySelector('dialog[open]')) this.again() })
      b.on('usage:progress', (p: { files: number; bytes: number }) => { if (this.looking) this.looked = p })
      b.on('usage:done', (d: UsageDone) => { this.looking = ''; if (d.error) { this.viewed = ''; this.lookError = d.error } else { this.viewed = d.root; this.viewPart = d.part } })
      b.on('deep:progress', (p: DeepProgress) => { if (this.digging) this.digging = p })
      b.on('deep:done', (d: DeepDone) => { this.digging = null; this.deep = d })
      b.on('sweep:progress', (p: Progress) => { if (this.sweeping) this.sweeping = p })
      b.on('sweep:done', (d: SweepDone) => void this.sweepDone(d))
      this.adopt(await api.GetState())
      for (const r of this.info!.rules) this.picked[r.id] = r.level === 'safe' && !this.unsure && !this.info!.settings.unpicked.includes(r.id)
      await this.scan()
      setInterval(() => void this.watch(), 5000)
      addEventListener('focus', () => void this.watch())
    } catch (e) { this.fatal = message(e) }
  }

  /** Lịch hoặc một cửa sổ khác có thể dọn hay đổi cài đặt trong lúc cửa sổ này đang mở. */
  private async watch() {
    if (this.job || this.sweeping || !this.info || document.querySelector('dialog[open]')) return
    const [s, stamp] = await Promise.all([this.quiet((a) => a.GetState()), this.quiet((a) => a.Stamp())])
    if (!s || stamp === undefined || this.job || this.sweeping || this.saving) return
    const scope = (x: Settings) => JSON.stringify([x.tempAgeDays, x.exclusions, x.drivesOff])
    const moved = scope(s.settings) !== scope(this.info.settings), ran = stamp !== this.seen || s.access !== this.info.access
    const was = this.unsure
    this.info.disks = s.disks; this.info.access = s.access; this.info.settingsError = s.settingsError
    if (JSON.stringify(s.settings) !== JSON.stringify(this.info.settings)) this.take(s.settings)
    if (!was && this.unsure) this.pickNone()
    if (!moved && !ran) return
    const since = this.scanAt
    this.seen = stamp; this.last = null
    await this.scan()
    if (!ran) return
    this.runs++
    const done = (await this.quiet((a) => a.GetHistory()))?.filter((r) => r.bytes > 0 && +new Date(r.started) + r.seconds * 1000 >= since) ?? []
    if (done.length) this.notice = { text: t(done.some((r) => r.trigger !== 'manual' && r.trigger !== 'deep') ? /*t*/ 'Lịch tự động vừa dọn {size}. Danh sách đã được đo lại.' : /*t*/ 'Một cửa sổ CleanAll khác vừa dọn {size}. Danh sách đã được đo lại.', { size: size(done.reduce((n, r) => n + r.bytes, 0)) }) }
  }

  /** Cửa sổ rộng thì mở sẵn mục lớn nhất, để thấy ngay bảng chi tiết dùng làm gì. */
  private preselect() {
    if (this.current || innerWidth <= 1040) return
    this.current = [...this.ready].sort((a, b) => this.results[b.id]!.bytes - this.results[a.id]!.bytes).find((r) => r.level === 'safe')?.id ?? null
  }

  private item(r: Result) {
    this.resuming = false
    this.results[r.id] = r
    if (this.current === r.id && r.count === 0) this.current = null
  }

  private hold() { this.held = true; setTimeout(() => (this.held = false), 700) }

  /** F5: quét lại trang đang đứng. */
  again() { if (this.page === 'clean') void this.rescan(); else if (this.page === 'deep') void this.dig() }

  /** Quét lại theo ý người dùng, bỏ kết quả của lượt dọn trước. */
  async rescan() { if (!this.job) { this.last = null; this.notice = null; await this.scan() } }

  async scan() {
    if (this.job || this.sweeping) return
    this.hold()
    this.scanAt = Date.now()
    this.stale = false; this.error = ''; this.results = {}; this.cleaned = {}; this.progress = null; this.scanId = ''; this.job = 'scan'
    try { await api.StartScan() } catch (e) { this.job = ''; this.error = message(e) }
  }

  async clean() {
    if (this.job || this.sweeping || !this.chosen.length) return
    this.hold()
    this.notice = null; this.error = ''; this.last = null; this.cleaned = {}; this.stopping = false; this.job = 'clean'
    this.before = Object.fromEntries(this.info!.disks.map((d) => [d.root, d.free]))
    this.progress = { id: this.chosen[0]!.id, bytes: 0, processed: 0, total: this.chosenBytes }
    try { await api.StartClean(this.scanId, this.chosen.map((r) => r.id)) }
    catch (e) { // chưa xoá gì; thường là vì kết quả đã cũ, nên đo lại luôn
      this.job = ''; this.progress = null
      const s = await this.quiet((a) => a.GetState())
      if (s && this.info) { this.take(s.settings); this.info.settingsError = s.settingsError }
      await this.scan()
      this.error = message(e)
    }
  }

  private async done(d: CleanDone) {
    this.job = ''; this.progress = null; this.stopping = false
    if (this.info && d.disks) this.info.disks = d.disks
    this.restore()
    for (const r of this.info!.rules) if (r.level === 'review') this.picked[r.id] = false // lượt sau phải tự tay chọn lại
    if (d.error) this.error = d.error
    else { this.last = d.run; this.runs++ }
    const err = this.error
    await this.scan() // đo lại để danh sách phản ánh đúng những gì còn trên máy
    this.error ||= err
  }

  async stop() { if (this.held) return; this.stopping = true; await api.CancelJob() }

  runs = $state(0) // tăng sau mỗi lượt dọn để trang Lịch sử tải lại
  percent = $derived(this.progress ? Math.round((this.progress.processed / (this.progress.total || 1)) * 100) : 0)

  /** Gọi backend mà không đụng tới thông báo đang hiện, dùng cho việc chạy nền. */
  async quiet<T>(f: (a: Api) => Promise<T>): Promise<T | undefined> { try { return await f(api) } catch { return undefined } }

  /** Gọi backend, đưa lỗi lên thanh thông báo chung và trả về undefined khi hỏng. */
  async call<T>(f: (a: Api) => Promise<T>): Promise<T | undefined> {
    try { this.error = ''; return await f(api) } catch (e) { this.error = message(e); return undefined }
  }

  async exclude(path: string) {
    if (this.held) return // danh sách dồn lên nên cú bấm thứ hai sẽ trúng mục kế tiếp
    this.hold()
    const s = await this.call((a) => a.Exclude(path))
    if (!s || !this.info) return
    this.take(s)
    this.undoable(t('Từ giờ luôn giữ lại {name}', { name: last(path) }), path, () => this.edit(path, false), this.notice)
  }
  /** Bỏ một thư mục khỏi danh sách. Gỡ bảo vệ là việc nguy hiểm hơn thêm, nên phải hoàn tác được. */
  async drop(path: string) {
    const before = this.notice
    if (await this.edit(path, false))
      this.undoable(t('Thôi giữ lại {name}', { name: last(path) }), path, () => this.edit(path, true), before)
  }
  async edit(path: string, add: boolean) {
    if (!(await this.keep((a) => a.EditFolder(path, add)))) return false
    this.notice = null; this.stale = true
    if (this.page === 'clean') void this.rescan()
    return true
  }
  private undoable(text: string, path: string, undo: () => Promise<unknown>, before: Notice | null) {
    this.notice = { text, path, before: before?.undo ? before : null, undo: () => void undo().then(() => { this.back = true; this.notice = before?.undo ? { ...before, text: t('Đã hoàn tác {name}. Hoàn tác tiếp {next}?', { name: last(path), next: last(before.path ?? '') }) } : null }) }
  }
  /** Không chắc danh sách giữ lại còn đủ, nên không được chọn sẵn thứ gì. */
  unsure = $derived(!!this.info && (!!this.info.settingsError || this.info.settings.keepLost))
  private pickNone() { this.aside = null; for (const r of this.info!.rules) this.picked[r.id] = false }
  pickSafe() { this.pick(this.info!.rules.filter((r) => r.level === 'safe'), true) }
  /** Người dùng tự tay chọn hoặc bỏ chọn. Mục an toàn bị bỏ chọn thì lần mở sau vẫn không chọn sẵn. */
  pick(rs: Rule[], on: boolean) {
    for (const r of rs) { this.picked[r.id] = on; if (this.aside) this.aside[r.id] = on }
    const ids = rs.filter((r) => r.level === 'safe').map((r) => r.id), old = this.info!.settings.unpicked
    const now = on ? old.filter((id) => !ids.includes(id)) : [...new Set([...old, ...ids])]
    if (now.length === old.length) return Promise.resolve()
    this.want = now
    this.info!.settings.unpicked = now
    return this.unpicking = this.unpicking.then(async () => {
      if (this.want !== now) return // đã có lượt đổi mới hơn, lượt đó sẽ gửi cả phần này
      await this.saveSettings({ unpicked: now })
      if (this.want === now) this.want = null
    })
  }
  private want: string[] | null = null // danh sách mới nhất chưa lưu xong; cài đặt backend trả về trong lúc đó là bản cũ
  private take(s: Settings) { this.info!.settings = this.want ? { ...s, unpicked: this.want } : s }
  private unpicking: Promise<void> = Promise.resolve()
  /** Chỉ chọn đúng các mục này, dùng khi xem thử một lịch. */
  only(ids: string[]) {
    this.go('clean')
    this.aside ??= { ...this.picked }
    for (const r of this.info!.rules) this.picked[r.id] = ids.includes(r.id)
  }
  private aside: Record<string, boolean> | null = null // lựa chọn của người dùng, cất đi trong lúc xem thử một lịch
  private restore() { if (this.aside) { Object.assign(this.picked, this.aside); this.aside = null } }
  private saving = false
  private async keep(f: (a: Api) => Promise<Settings>) {
    this.saving = true
    const out = await this.call(f)
    this.saving = false
    if (out && this.info) this.take(out)
    return !!out
  }
  /** Chỉ gửi đúng thứ vừa đổi, để cửa sổ đang giữ bản cũ không ghi đè phần còn lại. */
  async saveSettings(p: Patch) {
    if (!(await this.keep((a) => a.SaveSettings(p)))) return false
    if (p.tempAgeDays !== undefined) this.stale = true
    return true
  }
  async setLanguage(language: Settings['language']) {
    if (!(await this.saveSettings({ language }))) return false
    const s = await this.quiet((a) => a.GetState())
    if (s) this.adopt(s)
    return true
  }
  async setDrive(root: string, on: boolean) {
    if (!(await this.keep((a) => a.SetDrive(root, on))) || !this.info) return false
    for (const d of this.info.disks) if (d.root === root) d.on = on
    this.stale = true
    return true
  }
  stale = $state(false) // phạm vi quét đã đổi, cần quét lại khi về trang Dọn dẹp
  async saveSchedule(s: Schedule, off: string[]) {
    this.saving = true
    const out = await this.call((a) => a.SaveSchedule(s, off))
    this.saving = false
    if (out && this.info) this.take(out.settings)
    return out
  }
  /** Danh sách giữ lại có thể đã mất, nên bỏ chọn hết: không gì được xoá trước khi người dùng tự xem lại. */
  async reset() {
    if (!(await this.keep((a) => a.ResetSettings())) || !this.info) return
    this.info.settingsError = ''
    this.pickNone()
    if (this.job) this.stale = true
    else { this.last = null; await this.scan() }
  }
  go(p: Page) {
    if (p === 'clean' && this.page !== p && !this.job) this.last = null
    if (p !== 'clean' && this.job !== 'clean') this.restore()
    this.page = p; this.error = ''; this.notice = null
    if (p === 'clean' && this.stale) void this.rescan()
  }
}
export const store = new Store()
