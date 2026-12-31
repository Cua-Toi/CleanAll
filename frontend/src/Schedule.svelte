<script lang="ts">
  import { onMount } from 'svelte'
  import { cadenceName, cadences, cleanable, size, weekday, when } from './lib/format'
  import { locale, t } from './lib/i18n.svelte'
  import { store } from './lib/store.svelte'
  import type { Cadence, Rule, Run, Schedule, TaskState } from './lib/types'

  let s = $state<Schedule>($state.snapshot(store.info!.settings.schedule) as Schedule)
  let off = $state<string[]>([...store.info!.settings.autoOff])
  let states = $state<TaskState[]>([]), runs = $state<Run[]>([])
  let saving = $state(false), saved = $state(false), again = false
  let limit = $state<number | null>(s.onlyBelowGB || 30)
  const limitOk = $derived(limit !== null && Number.isInteger(limit) && limit >= 1 && limit <= 10000)

  onMount(() => void store.quiet((a) => a.GetSchedule()).then((i) => { if (i) states = i.states }))
  $effect(() => { void store.runs; void store.quiet((a) => a.GetHistory()).then((h) => { if (h) runs = h }) })

  // Lưu ngay khi đổi. Đổi tiếp trong lúc đang lưu thì lưu thêm một lượt với giá trị mới nhất.
  async function save() {
    if (saving) { again = true; return }
    saving = true; saved = false
    do {
      again = false
      const out = await store.saveSchedule($state.snapshot(s) as Schedule, [...off])
      if (out) { states = out.states; saved = true }
      else if (!again) { s = $state.snapshot(store.info!.settings.schedule) as Schedule; off = [...store.info!.settings.autoOff] }
    } while (again)
    saving = false
  }
  // Ngưỡng xét riêng từng ổ: ổ còn rộng thì lịch bỏ qua ổ đó.
  const roomy = (root: string) => s.onlyBelowGB > 0 && (store.info!.disks.find((d) => d.root === root)?.free ?? 0) >= s.onlyBelowGB * locale.unit ** 3
  const enough = $derived(store.drives.length > 0 && store.drives.every((d) => roomy(d.root)))
  const bytesOf = (r: Rule) => Object.entries(store.results[r.id]?.drives ?? {}).reduce((a, [d, n]) => a + (enough || !roomy(d) ? n : 0), 0)
  const two = (n: number) => String(n).padStart(2, '0')
  const hours = Array.from({ length: 24 }, (_, i) => two(i))
  const minutes = (cur: string) => [...new Set([...Array.from({ length: 12 }, (_, i) => two(i * 5)), cur])].sort()
  const rulesOf = (c: Cadence) => store.info!.rules.filter((r) => r.cadence === c && r.level === 'safe' && !r.admin) // tác vụ luôn chạy quyền thường, kể cả khi cửa sổ này có quyền quản trị
  // Bỏ chọn ở trang Dọn dẹp thì lịch cũng không dọn. Chọn lại ở đây là chọn lại cả hai nơi.
  const skip = (id: string) => off.includes(id) || store.info!.settings.unpicked.includes(id)
  async function flip(r: Rule, on: boolean) {
    if (on && store.info!.settings.unpicked.includes(r.id)) await store.pick([r], true)
    off = on ? off.filter((x) => x !== r.id) : [...off, r.id]; void save()
  }
  const left = (rs: Rule[]) => rs.filter((r) => !off.includes(r.id) && skip(r.id))
  // Dựa trên lần quét gần nhất nên không phải quét thêm.
  const preview = (rs: Rule[]) => {
    const on = rs.filter((r) => !skip(r.id) && bytesOf(r) > 0), ready = on.filter((r) => cleanable(store.results[r.id]))
    return { ready, bytes: ready.reduce((a, r) => a + bytesOf(r), 0), wait: [...new Set(on.map((r) => t(store.results[r.id]!.blockedBy)).filter(Boolean))] }
  }
  const skipAdmin = (c: Cadence) => store.info!.rules.filter((r) => r.cadence === c && r.level === 'safe' && r.admin).reduce((a, r) => a + bytesOf(r), 0)
  const lastOf = (c: Cadence) => runs.find((r) => r.trigger === c)
  const desc: Record<Cadence, string> = { daily: /*t*/ 'File tạm và nhật ký cũ', weekly: /*t*/ 'Cache của trình duyệt và ứng dụng', monthly: /*t*/ 'Bộ cài cập nhật, cache đồ hoạ, gói lập trình đã tải' }
</script>

<div class="page">
  <h1>{t('Lịch tự động')}</h1>
  {#if store.info!.settingsError}<p class="lead">{t('Chưa đọc được lịch của bạn, các lần chạy đang tạm ngưng. Bấm Đặt lại cài đặt ở phía trên rồi đặt lịch lại.')}</p>{:else}
  <p class="lead">{t('Đến giờ, {os} mở CleanAll chạy ngầm, dọn xong rồi thoát. Lịch chỉ dọn mục an toàn; mục cần bạn xem trước thì không bao giờ tự xoá. Lỡ giờ vì máy tắt thì sẽ dọn bù khi máy bật.', { os: locale.os })}</p>
  <p class="state small" aria-live="polite">{saving ? t('Đang lưu') : saved ? t('Đã lưu') : ''}</p>

  {#each cadences as c (c)}
    {@const p = s[c]}{@const st = states.find((x) => x.cadence === c)}{@const last = lastOf(c)}{@const rs = rulesOf(c)}{@const pre = preview(rs)}
    <section class={c}>
      <div class="line">
        <div class="t"><h2 id="t-{c}">{cadenceName(c)}</h2><p>{t(desc[c])}</p></div>
        <div class="when">
          {#if c === 'weekly'}<select aria-label={t('Thứ')} bind:value={s.weekly.weekday} onchange={save}>{#each [1, 2, 3, 4, 5, 6, 0] as d}<option value={d}>{weekday(d)}</option>{/each}</select>{/if}
          {#if c === 'monthly'}<select aria-label={t('Ngày trong tháng')} bind:value={s.monthly.day} onchange={save}>{#each Array.from({ length: 28 }, (_, i) => i + 1) as d}<option value={d}>{t('Ngày {n}', { n: d })}</option>{/each}</select>{/if}
          <select aria-label={t('Giờ')} value={p.time.slice(0, 2)} onchange={(e) => { s[c].time = e.currentTarget.value + p.time.slice(2); void save() }}>{#each hours as h}<option value={h}>{t('{h} giờ', { h })}</option>{/each}</select>
          <select aria-label={t('Phút')} value={p.time.slice(3)} onchange={(e) => { s[c].time = p.time.slice(0, 3) + e.currentTarget.value; void save() }}>{#each minutes(p.time.slice(3)) as m}<option value={m}>{t('{n} phút', { n: m })}</option>{/each}</select>
        </div>
        <input type="checkbox" role="switch" class="sw" aria-labelledby="t-{c}" bind:checked={s[c].enabled} onchange={save} />
      </div>
      <p class="small">
        {#if p.enabled && st?.next}{t('Lần tới: {when}.', { when: when(st.next) })}{:else if p.enabled && st && !saving}{t('{os} chưa nhận lịch này. Tắt rồi bật lại để đăng ký lần nữa.', { os: locale.os })}{:else if !p.enabled}{t('Đang tắt. Chọn giờ rồi gạt công tắc để bật.')}{/if}
        {#if last}{t('Lần gần nhất: {when}.', { when: when(last.started) })} {last.bytes ? t('Dọn {size}.', { size: size(last.bytes) }) : t(last.note || /*t*/ 'Không có gì để dọn.')}{/if}
      </p>
      <p class="small">
        {#if !store.drives.length}{t('Bạn đã tắt mọi ổ đĩa nên lịch sẽ không dọn gì.')}{:else if store.job === 'scan'}{t('Đang quét để xem trước.')}{:else if enough}{t('Nếu chạy bây giờ: bỏ qua, vì ổ nào cũng còn trống trên {n} GB.', { n: s.onlyBelowGB })} {#if pre.ready.length}<button class="link" disabled={store.job !== ''} onclick={() => store.only(pre.ready.map((r) => r.id))}>{t('Vẫn xem và dọn {size}', { size: size(pre.bytes) })}</button>{/if}{:else if pre.ready.length}{t('Nếu chạy bây giờ: dọn {size}.', { size: size(pre.bytes) })} <button class="link" disabled={store.job !== ''} onclick={() => store.only(pre.ready.map((r) => r.id))}>{t('Xem và dọn ngay')}</button>{:else}{t('Nếu chạy bây giờ: không có gì để dọn.')}{/if}
        {#if store.drives.length && left(rs).length}{t('Không dọn {list}, vì bạn đã bỏ chọn ở trang Dọn dẹp.', { list: left(rs).map((r) => r.name).join(', ') })}{/if}
        {#if store.drives.length && skipAdmin(c)}{t('Lịch không dọn {size} cần quyền quản trị.', { size: size(skipAdmin(c)) })}{/if}
        {#if pre.wait.length && !enough}{t('{apps} đang mở nên sẽ được bỏ qua.', { apps: pre.wait.join(', ') })}{/if}
      </p>
      <details><summary>{t('Chọn nhóm nào được tự dọn (đang chọn {n} trong {total})', { n: rs.filter((r) => !skip(r.id)).length, total: rs.length })}</summary>
        <ul>{#each rs as r (r.id)}<li><label><input type="checkbox" checked={!skip(r.id)} onchange={(e) => flip(r, e.currentTarget.checked)} /><span>{r.name}{#if store.results[r.id]?.count}<small class="n">{size(store.results[r.id]!.bytes)}</small>{/if}</span></label></li>{/each}</ul>
      </details>
    </section>
  {/each}

  <section class="opts">
    <label><input type="checkbox" class="sw" role="switch" checked={s.onlyBelowGB > 0} disabled={!limitOk} onchange={(e) => { s.onlyBelowGB = e.currentTarget.checked ? limit! : 0; void save() }} /><span>{store.drives.length > 1 ? t('Chỉ dọn ổ nào còn trống ít hơn') : t('Chỉ dọn khi ổ đĩa còn trống ít hơn')}</span></label>
    <input type="number" min="1" max="10000" aria-label={t('Ngưỡng GB còn trống')} bind:value={limit} aria-invalid={!limitOk} aria-describedby="lim" onchange={() => { if (limitOk && s.onlyBelowGB && s.onlyBelowGB !== limit) { s.onlyBelowGB = limit!; void save() } }} /> GB
    <span id="lim" class="bad" role="status">{limitOk ? '' : t('Nhập số nguyên từ 1 đến 10.000.')}</span>
  </section>
  <section class="opts"><label><input type="checkbox" class="sw" role="switch" bind:checked={s.notify} onchange={save} /><span>{t('Báo cho tôi sau mỗi lần dọn được gì đó')}</span></label></section>
  <p class="small">{t('Ứng dụng đang mở đúng giờ hẹn thì cache của nó được bỏ qua lần đó. Nên chọn giờ bạn thường nghỉ.')} {locale.os === 'Windows' ? t('Mục cần quyền quản trị không nằm trong lịch.') : ''}</p>
  {/if}
</div>

<style>
  .lead { color: var(--soft); margin-top: 6px; max-width: 68ch; }
  .state { min-height: 20px; padding: 4px 0 8px; box-sizing: content-box; }
  section { padding: 16px 0 14px; border-top: 1px solid var(--line); }
  .line { display: flex; align-items: center; gap: 16px; }
  .t { flex: 1; min-width: 0; padding-left: 14px; border-left: 4px solid var(--c); }
  .t p { color: var(--soft); }
  .daily { --c: var(--daily); } .weekly { --c: var(--weekly); } .monthly { --c: var(--monthly); }
  .when { display: flex; gap: 8px; }
  section > .small, details { padding-left: 18px; margin-top: 6px; }
  summary { cursor: pointer; color: var(--soft); font-size: 12.5px; }
  li small { margin-left: 8px; }
  details ul { columns: 2; padding: 8px 0 0 14px; }
  li { break-inside: avoid; padding: 3px 0; }
  label { display: flex; align-items: center; gap: 10px; cursor: pointer; }
  .opts { display: flex; align-items: center; gap: 8px; min-height: 66px; }
  .opts input[type='number'] { width: 84px; }
</style>
