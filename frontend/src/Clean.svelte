<script lang="ts">
  import { tick, untrack } from 'svelte'
  import Detail from './Detail.svelte'
  import DiskLens from './DiskLens.svelte'
  import { cadenceName, cadences, cleanable, num, size } from './lib/format'
  import { locale, t } from './lib/i18n.svelte'
  import { store } from './lib/store.svelte'
  import type { Cadence, Rule } from './lib/types'

  const hint: Record<Cadence, string> = { daily: /*t*/ 'Sinh ra liên tục, dọn lúc nào cũng được', weekly: /*t*/ 'Tự tạo lại, dọn quá dày sẽ làm ứng dụng chậm', monthly: /*t*/ 'Phải tải lại hoặc tạo lại khi cần' }
  const sum = (rs: Rule[]) => rs.reduce((a, r) => a + store.results[r.id]!.bytes, 0)
  const groups = $derived(cadences.map((c) => {
    const items = store.list.filter((r) => r.cadence === c), usable = items.filter((r) => cleanable(store.results[r.id]))
    const on = usable.filter((r) => store.picked[r.id])
    return { c, items, usable, all: items.length > 0 && on.length === items.length, some: on.length > 0, bytes: sum(items), chosen: sum(on) }
  }).filter((g) => g.items.length))
  const res = (r: Rule) => store.results[r.id]
  const clear = $derived(store.info!.rules.filter((r) => res(r)?.count === 0 && !res(r)!.kept))
  const kept = $derived(store.info!.settings.exclusions)
  const keptBytes = $derived(Object.values(store.results).reduce((a, r) => a + r.keptBytes, 0))
  const review = $derived(store.chosen.filter((r) => r.level === 'review'))
  const safe = $derived(store.chosen.filter((r) => r.level === 'safe'))
  const scanning = $derived(store.drives.length === 1 ? t('Đang quét ổ {drive}', { drive: store.drives[0]!.drive }) : t('Đang quét {n} ổ đĩa', { n: store.drives.length }))
  // Sau khi dọn: chỉ nói tới ổ vừa có thêm chỗ; dọn không được gì thì nói ổ hệ thống.
  const freed = $derived.by(() => {
    const got = store.drives.filter((d) => store.last?.drives?.[d.root]), ds = got.length ? got : store.drives.slice(0, 1)
    return ds.map((d) => {
      const was = store.before[d.root] ?? d.free
      if (!got.length || d.free <= was) return t('{drive} đang trống {size}', { drive: d.drive, size: size(d.free) })
      const exact = size(was) === size(d.free), from = size(was, exact), to = size(d.free, exact)
      return from === to ? '' : t('{drive} trống {from} trước khi dọn, giờ trống {to}', { drive: d.drive, from, to })
    }).filter(Boolean).map((x) => x + '. ').join('')
  })
  /** Ổ của một mục, chỉ nêu khi không phải toàn bộ nằm ở ổ hệ thống. */
  const where = (r: Rule) => {
    const on = Object.entries(res(r)!.drives ?? {}).filter(([, n]) => n > 0).sort((a, b) => b[1] - a[1]).map(([d]) => d)
    return on.some((d) => d !== store.info!.disks[0]?.root) ? on.map((d) => store.name(d)).join(', ') : ''
  }
  const off = $derived(!store.drives.length) // người dùng tắt hết ổ: không quét gì thì không được nói là máy sạch
  const busy = $derived(store.job !== ''), locked = $derived(busy || !!store.info!.settingsError)
  const adminBytes = $derived(sum(store.list.filter((r) => res(r)!.needsAdmin)))
  const skipped = $derived(store.last?.items.filter((i) => i.skipped > 0) ?? [])
  const stopped = $derived(!busy && !store.scanId)
  const cleaned = $derived((store.last?.items ?? []).filter((i) => i.bytes > 0).sort((a, b) => b.bytes - a.bytes))
  const noPlan = $derived(!cadences.some((c) => store.info!.settings.schedule[c].enabled))
  const canClean = $derived(!busy && !store.sweeping && !!store.scanId && store.chosen.length > 0 && !store.info!.settingsError)
  const nameOf = (id: string) => store.info!.rules.find((r) => r.id === id)?.name ?? id
  const rest = $derived([
    review.length > 0 && t('Trong phần đã chọn, {size} nên cân nhắc trước khi xoá.', { size: size(sum(review)) }),
    sum(safe) < store.safeBytes && t('Còn {size} an toàn chưa chọn.', { size: size(store.safeBytes - sum(safe)) }),
    store.reviewBytes > sum(review) && t(review.length ? /*t*/ 'Còn {size} cần cân nhắc chưa chọn.' : /*t*/ 'Còn {size} nên cân nhắc trước khi xoá.', { size: size(store.reviewBytes - sum(review)) }),
    store.waitBytes > 0 && t(adminBytes ? /*t*/ '{size} đang chờ bạn đóng ứng dụng hoặc cấp quyền quản trị.' : /*t*/ '{size} đang chờ bạn đóng ứng dụng.', { size: size(store.waitBytes) }),
  ].filter(Boolean).join(' ') || t('Mọi mục tìm thấy đều an toàn để xoá.'))

  let dialog = $state<HTMLDialogElement>(), ask = $state(true)
  let width = $state(innerWidth)
  const narrow = $derived(width <= 1040), covered = $derived(narrow && !!store.current && !!store.results[store.current])
  $effect(() => { if (narrow) untrack(() => (store.current = null)) }) // thu nhỏ cửa sổ thì đừng để chi tiết đè lên danh sách

  const status = (r: Rule) => {
    const x = res(r)!
    if (x.needsAdmin) return t('Cần quyền quản trị')
    if (x.blockedBy) return t('{app} đang mở', { app: t(x.blockedBy) })
    return r.level === 'review' ? t('Cân nhắc trước khi xoá') : ''
  }
  function start() {
    if (!canClean || dialog?.open) return
    if (review.length || store.info!.settings.askSafe) { ask = true; dialog?.showModal() } else void store.clean()
  }
  async function go(onlySafe: boolean) {
    dialog?.close()
    if (onlySafe) store.pick(review, false)
    if (!ask) await store.saveSettings({ askSafe: false })
    void store.clean()
  }
  // Đang có mục được chọn thì bấm là bỏ hết. Chưa có thì chọn các mục an toàn; mục cần cân nhắc phải tự tay chọn.
  async function toggle(g: (typeof groups)[number], box: HTMLInputElement) {
    const safe = g.usable.filter((r) => r.level === 'safe'), to = !g.some
    store.pick(to && safe.length ? safe : g.usable, to)
    await tick()
    const now = groups.find((x) => x.c === g.c) // trình duyệt đã tự đổi ô tick, phải đặt lại theo dữ liệu
    if (now) { box.checked = now.all; box.indeterminate = now.some && !now.all }
  }

  // Cả danh sách là một điểm dừng của phím Tab. Mũi tên để đi, Space để chọn, Enter để xem chi tiết.
  let cursor = $state('')
  const keys = $derived(groups.flatMap((g) => [g.c as string, ...g.items.map((r) => r.id)]))
  const at = $derived(keys.includes(cursor) ? cursor : keys[0])
  function listKeys(e: KeyboardEvent) {
    const row = (e.target as HTMLElement).closest<HTMLElement>('[data-row]')?.dataset.row
    if (!row) return
    const rule = store.list.find((r) => r.id === row)
    if (e.key === ' ' && rule && (e.target as HTMLElement).tagName === 'BUTTON') {
      e.preventDefault()
      if (!locked && cleanable(res(rule))) store.pick([rule], !store.picked[rule.id])
      return
    }
    const i = keys.indexOf(row), to = { ArrowDown: i + 1, ArrowUp: i - 1, Home: 0, End: keys.length - 1 }[e.key]
    if (to === undefined) return
    e.preventDefault()
    const key = keys[Math.min(keys.length - 1, Math.max(0, to))]!
    document.querySelector<HTMLElement>(`[data-row="${key}"] .nav`)?.focus()
    if (!narrow && store.results[key]) store.current = key
  }
</script>

<svelte:window bind:innerWidth={width} onkeydown={(e) => { if (e.key === 'Enter' && (locale.os === 'macOS' ? e.metaKey : e.ctrlKey)) { e.preventDefault(); start() } }} />

{#snippet did()}<ul class="did">{#each cleaned as i (i.id)}<li><span>{nameOf(i.id)}</span><b class="n">{size(i.bytes)}</b></li>{/each}</ul>{/snippet}
{#snippet all()}{#if sum(safe) < store.safeBytes}<button class="link" onclick={() => store.pickSafe()}>{t('Chọn hết phần an toàn')}</button>{/if}{/snippet}

<div class="wrap" class:solo={!store.list.length && !busy}>
  <section class="main">
    <header inert={covered}>
      <div class="head" aria-live="polite">
        {#if store.job === 'clean' && store.progress}
          <h1 class="n">{t('Đang dọn, đã lấy lại {size}', { size: size(store.progress.bytes) })}</h1>
          <p>{nameOf(store.progress.id)}</p>
        {:else if store.last}
          <h1>{t(store.last.cancelled ? /*t*/ 'Đã dừng, lấy lại được {size}' : /*t*/ 'Đã dọn {size}', { size: size(store.last.bytes) })}</h1>
          <p>{freed}
            {#if skipped.length}{t('Giữ lại {n} mục: {list}', { n: num(store.last.skipped), list: skipped.slice(0, 2).map((i) => `${nameOf(i.id)} (${t(i.reason)})`).join(', ') })}{skipped.length > 2 ? t(' và {n} nhóm khác', { n: skipped.length - 2 }) : ''}.{/if}
            {t(store.last.note)}
            {#if store.job === 'scan'}{t('Đang đo lại phần còn lại.')}{:else if stopped}{t('Bạn đã dừng việc đo lại, hãy quét lại để biết còn gì.')}{/if}
            {#if store.last.hasLog}<button class="link" onclick={() => store.call((a) => a.OpenLog(store.last!.id))}>{t('Mở nhật ký từng file')}</button>{/if}</p>
        {:else if off}
          <h1>{t('Bạn đã tắt mọi ổ đĩa')}</h1>
          <p>{t('CleanAll chưa quét gì nên không biết máy có gì để dọn.')} <button class="link" onclick={() => store.go('settings')}>{t('Bật lại ổ trong Cài đặt')}</button></p>
        {:else if store.job === 'scan'}
          <h1>{store.resuming ? t('Đang xoá nốt phần dở') : scanning}</h1>
          <p class="n">{#if store.resuming}{t('Lượt dọn trước bị ngắt giữa chừng. Xoá xong phần đó thì CleanAll sẽ quét.')}{:else}{t('Đã xem {n} trên {total} nhóm, tìm thấy {size}. Quét không xoá gì.', { n: store.scanned, total: store.info!.rules.length, size: size(store.foundBytes) })}{/if}</p>
        {:else if stopped}
          <h1>{t('Đã dừng quét')}</h1>
          <p>{t('Mới xem {n} trên {total} nhóm. Hãy quét lại cho đủ rồi mới dọn được.', { n: store.scanned, total: store.info!.rules.length })}</p>
        {:else if store.info!.settingsError}
          <h1>{t('Tìm thấy {size}, chưa dọn được', { size: size(store.foundBytes) })}</h1>
          <p>{t('Đặt lại cài đặt ở phía trên rồi mới dọn được.')}</p>
        {:else if store.chosenBytes > 0}
          <h1>{t(store.chosenBytes === store.safeBytes ? /*t*/ 'Dọn được ngay {size}' : /*t*/ 'Đã chọn {size}', { size: size(store.chosenBytes) })}</h1>
          <p>{rest} {@render all()}</p>
        {:else if store.foundBytes > 0}
          <h1>{store.safeBytes ? t('Chưa chọn mục nào') : store.reviewBytes ? t('Có {size} cần bạn xem trước', { size: size(store.reviewBytes) }) : t('{size} chưa dọn được lúc này', { size: size(store.waitBytes) })}</h1>
          <p>{rest} {@render all()}</p>
        {:else}
          <h1>{t('Máy đang sạch')}</h1>
          <p>{t('Cache và file tạm không còn gì đáng dọn.')} <button class="link" onclick={() => store.go('deep')}>{t('Quét sâu để tìm bộ cài, file trùng, bản build')}</button></p>
        {/if}
      </div>
      {#if !off}<DiskLens />{/if}
    </header>

    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="list" inert={covered} onkeydown={listKeys} onfocusin={(e) => { const k = (e.target as HTMLElement).closest<HTMLElement>('[data-row]')?.dataset.row; if (k) cursor = k }}>
      {#each groups as g (g.c)}
        <section aria-label={cadenceName(g.c)}>
          <div class="ghead" data-row={g.c}>
            <input class="nav" type="checkbox" tabindex={at === g.c ? 0 : -1} checked={g.all} indeterminate={g.some && !g.all} disabled={locked || !g.usable.length} aria-label={t('Cả nhóm {name}', { name: cadenceName(g.c) })} onchange={(e) => toggle(g, e.currentTarget)} />
            <span class="dot {g.c}"></span><h2>{cadenceName(g.c)}</h2><small>{t(hint[g.c])}</small>
            <span class="n sum">{#if g.chosen && g.chosen !== g.bytes}<small>{t('chọn {size} trên', { size: size(g.chosen) })}</small> {/if}<strong>{size(g.bytes)}</strong></span>
          </div>
          <ul>
            {#each g.items as r, i (r.id)}
              {@const x = res(r)!}
              {#if r.dev && !g.items[i - 1]?.dev}<li class="devh small">{t('Của công cụ lập trình')}</li>{/if}
              <li class="row" data-row={r.id} class:sel={store.current === r.id} class:dim={!cleanable(x)}>
                <input type="checkbox" tabindex="-1" bind:checked={() => !!store.picked[r.id] && cleanable(x), (v) => store.pick([r], v)} disabled={locked || !cleanable(x)} aria-label={t('Chọn {name}', { name: r.name })} />
                <button class="name nav" tabindex={at === r.id ? 0 : -1} aria-expanded={store.current === r.id} onclick={() => (store.current = r.id)}><span>{r.name}</span><small class:rev={r.level === 'review'}>{status(r)}</small>{#if store.drives.length > 1 && where(r)}<em class="at" title={t('Ổ đĩa có mục này')}>{where(r)}</em>{/if}<b class="n">{size(x.bytes)}</b><i class="vh">{!cleanable(x) ? '' : store.picked[r.id] ? t('đang chọn') : t('chưa chọn')}</i></button>
              </li>
            {/each}
          </ul>
        </section>
      {/each}
      {#if store.last && store.job !== 'clean' && !store.list.length}
        <div class="blank">
          {#if cleaned.length}<h2>{t('Vừa dọn')}</h2>{@render did()}{/if}
        </div>
      {:else if store.last && store.job !== 'clean' && cleaned.length}
        <details><summary>{t('Vừa dọn {n} nhóm, {size}', { n: cleaned.length, size: size(store.last.bytes) })}</summary>{@render did()}</details>
      {/if}
      {#if !busy && !store.list.length && !stopped && !off}
        <div class="blank">
          {#if noPlan}<p>{t('Rác sẽ lại sinh ra khi bạn dùng máy. Đặt lịch thì CleanAll tự dọn phần an toàn cho bạn.')}</p><button class="btn main" onclick={() => store.go('schedule')}>{t('Đặt lịch tự động')}</button>
          {:else}<p>{t('Lịch tự động đang bật, bạn không cần làm gì thêm.')}</p>{/if}
        </div>
      {/if}
      {#if !busy && !stopped && !off && store.list.length}<p class="more">{t('Danh sách này chỉ gồm cache và file tạm ở những chỗ đã biết.')} <button class="link" onclick={() => store.go('deep')}>{t('Quét sâu để tìm bộ cài, file trùng, bản build')}</button></p>{/if}
      {#if !busy && kept.length}
        <details><summary>{t('Bạn đang giữ lại {n} chỗ', { n: kept.length })}{keptBytes ? `, ${size(keptBytes)}` : ''}</summary>
          <ul class="kept">{#each kept as p (p)}<li><span class="path">{p}</span><button class="link" aria-label={t('Thôi giữ lại {name}', { name: p })} onclick={() => store.drop(p)}>{t('Thôi giữ lại')}</button></li>{/each}</ul></details>
      {/if}
      {#if clear.length && !busy && !stopped && !off}
        <details><summary>{t('{n} nhóm không có gì để dọn', { n: clear.length })}</summary><p>{clear.map((r) => r.name).join(', ')}.</p></details>
      {/if}
    </div>

    <footer>
      {#if store.job === 'clean' && store.progress}
        <button class="btn" disabled={store.stopping || store.held} onclick={() => store.stop()}>{store.stopping ? t('Đang dừng') : t('Dừng')}</button>
        <div class="bar" role="progressbar" aria-label={t('Tiến độ dọn')} aria-valuemin="0" aria-valuemax="100" aria-valuenow={store.percent}><span style:width="{store.percent}%"></span></div>
        <span class="n pc">{store.percent}%</span>
      {:else}
        <p class="small keys">{t('Mũi tên lên xuống để đi, phím cách để chọn, Enter để xem chi tiết.')}</p>
        <p class="small say">{#if store.list.length && !stopped}{t('Xoá hẳn, không qua Thùng rác.')}{/if}
          {#if adminBytes > 0}<button class="link" disabled={busy} onclick={() => store.call((a) => a.RelaunchElevated())}>{t('Mở lại bằng quyền quản trị')}</button> {t('để dọn thêm {size} của Windows.', { size: size(adminBytes) })}{/if}</p>
        {#if store.job === 'scan'}<button class="btn" disabled={store.stopping || store.held} onclick={() => store.stop()}>{t('Dừng quét')}</button>
        {:else if !off}<button class="btn" class:main={stopped} title="F5" onclick={() => store.rescan()}>{t('Quét lại')}</button>{/if}
        {#if store.list.length && !stopped}<button class="btn main n" title={locale.os === 'macOS' ? '⌘↩' : 'Ctrl+Enter'} disabled={!canClean} onclick={start}>{store.chosen.length ? t('Dọn {size}', { size: size(store.chosenBytes) }) : t('Dọn')}</button>{/if}
      {/if}
    </footer>
  </section>
  {#if store.list.length || busy}<Detail {narrow} />{/if}
</div>

<dialog bind:this={dialog} aria-labelledby="dlg">
  <h2 id="dlg">{t('Xoá hẳn {size}?', { size: size(store.chosenBytes) })}</h2>
  <p>{t('Không khôi phục được. CleanAll không chuyển vào Thùng rác, vì để trong đó thì ổ đĩa vẫn đầy.')}</p>
  <ul>
    {#each review as r (r.id)}<li><h3>{r.name}, {size(res(r)?.bytes ?? 0)}</h3><p>{r.effect}</p></li>{/each}
    {#if safe.length}<li><h3>{t(review.length ? /*t*/ 'Cùng với {n} nhóm an toàn, {size}' : /*t*/ '{n} nhóm an toàn, {size}', { n: safe.length, size: size(sum(safe)) })}</h3>
      <ul class="safe">{#each safe as r (r.id)}<li><div><span>{r.name}</span><b class="n">{size(res(r)?.bytes ?? 0)}</b></div><small>{r.effect}</small></li>{/each}</ul></li>{/if}
  </ul>
  {#if !review.length}<label class="again"><input type="checkbox" bind:checked={() => !ask, (v) => (ask = !v)} />{t('Lần sau không hỏi khi chỉ dọn mục an toàn')}</label>{/if}
  <div class="acts">
    <!-- svelte-ignore a11y_autofocus -->
    <button class="btn" autofocus onclick={() => dialog?.close()}>{t('Để tôi xem lại')}</button>
    {#if review.length && safe.length}<button class="btn" onclick={() => go(true)}>{t('Chỉ dọn {size} an toàn', { size: size(sum(safe)) })}</button>{/if}
    <button class="btn" class:main={!review.length} class:risk={review.length} onclick={() => go(false)}>{t('Dọn {size}', { size: size(store.chosenBytes) })}</button>
  </div>
</dialog>

<style>
  .wrap { display: grid; grid-template-columns: minmax(0, 1fr) clamp(320px, 27vw, 480px); height: 100%; }
  .solo { grid-template-columns: minmax(0, 1fr); }
  .main { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
  .main { --side: max(28px, calc((100% - 920px) / 2)); }
  header { padding: 22px var(--side) 12px; }
  .head { min-height: 72px; padding-bottom: 12px; }
  .head p { color: var(--soft); max-width: 75ch; }
  .list { flex: 1; overflow-y: auto; padding: 0 var(--side) 16px; min-height: 0; }
  .ghead { display: flex; align-items: center; gap: 10px; padding: 14px 10px 4px; position: sticky; top: 0; background: var(--surface); z-index: 1; }
  .ghead small { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ghead h2 { white-space: nowrap; }
  .ghead strong { font-weight: 600; }
  .ghead .sum { display: flex; align-items: baseline; gap: 6px; }
  .ghead .sum small { flex: none; }
  .devh { padding: 8px 10px 2px 36px; }
  .dot { width: 10px; height: 18px; border-radius: 2px; }
  .daily { background: var(--daily); } .weekly { background: var(--weekly); } .monthly { background: var(--monthly); }
  .row { display: flex; align-items: center; gap: 10px; padding: 0 10px; border-radius: 6px; }
  .row:hover { background: var(--ground); }
  .row.sel { background: var(--pick); }
  .name { flex: 1; min-width: 0; display: flex; align-items: baseline; gap: 12px; padding: 7px 0; }
  .name:focus-visible { outline: none; }
  .row:has(.name:focus-visible) { outline: 2px solid var(--weekly); outline-offset: -1px; }
  .keys { display: none; }
  .list:has(.nav:focus-visible) ~ footer .keys { display: block; }
  .list:has(.nav:focus-visible) ~ footer .say { display: none; }
  .name span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .name small { flex: 1; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .name b { font-weight: 500; min-width: 72px; text-align: right; }
  .name .rev { flex: 1 0 auto; } /* lời nhắc cân nhắc không bao giờ bị cắt; tên ổ nhường chỗ */
  .at { flex: 0 1 auto; min-width: 0; font-style: normal; font-size: 12.5px; color: var(--soft); max-width: 200px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .dim span, .dim b { color: var(--soft); }
  .rev { color: var(--monthly); }
  :global(:root:not([data-theme='dark'])) .rev { color: #855300; }
  details { padding: 14px 10px 0; color: var(--soft); }
  .more { padding: 14px 10px 0; color: var(--soft); }
  summary { cursor: pointer; }
  details p { padding: 6px 0 0 14px; font-size: 12.5px; }
  footer { display: flex; align-items: center; justify-content: flex-end; gap: 10px; padding: 12px var(--side); border-top: 1px solid var(--line); min-height: 62px; }
  footer p { flex: 1; }
  .pc { min-width: 40px; text-align: right; font-weight: 500; }
  .blank { padding: 14px 10px; max-width: 560px; }
  .did { margin: 6px 0 10px; max-width: 560px; }
  .did li { display: flex; justify-content: space-between; padding: 6px 0; border-top: 1px solid var(--line); }
  .did b { font-weight: 500; }
  .blank p { color: var(--soft); margin-bottom: 14px; }
  .kept { padding: 6px 0 0 14px; }
  .kept li { display: flex; justify-content: space-between; gap: 16px; padding: 3px 0; font-size: 12.5px; }
  .kept button { white-space: nowrap; }
  .again { display: flex; gap: 10px; align-items: center; margin: -6px 0 20px; cursor: pointer; }
  .bar { flex: 1; height: 10px; border-radius: 5px; background: var(--sunken); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--act); transition: width 0.15s linear; }
  dialog { margin: auto; width: min(540px, calc(100vw - 40px)); border: 0; border-radius: 10px; padding: 24px; background: var(--surface); color: var(--ink); box-shadow: 0 18px 60px rgb(10 16 35 / 0.35); }
  dialog::backdrop { background: rgb(15 22 42 / 0.5); }
  dialog ul { display: grid; gap: 14px; margin: 16px 0 22px; max-height: 46vh; overflow-y: auto; padding-right: 8px; }
  dialog ul.safe { display: block; margin: 4px 0 0; max-height: none; overflow: visible; padding: 0; }
  .safe li { padding: 6px 0; border-top: 1px solid var(--line); }
  .safe div { display: flex; justify-content: space-between; gap: 16px; }
  .safe b { font-weight: 500; }
  .safe small { display: block; }
  dialog p { color: var(--soft); }
  .acts { display: flex; justify-content: flex-end; gap: 10px; }
  @media (max-width: 1040px) { .wrap { grid-template-columns: minmax(0, 1fr); position: relative; } .main { --side: 20px; } }
  @media (max-width: 760px) {
    .name { flex-wrap: wrap; column-gap: 8px; row-gap: 0; } .name span { flex: 1; } .name small:not(:empty) { flex: 1 0 100%; order: 3; white-space: normal; } .name small:empty { display: none; }
    .ghead > small { display: none; } .ghead .sum { margin-left: auto; } footer { flex-wrap: wrap; } footer .say, footer .keys { flex: 1 0 100%; }
    .acts { flex-wrap: wrap; }
  }
  @media (max-height: 640px) {
    header { padding-top: 14px; } .head { min-height: 0; }
    .main { display: block; overflow-y: auto; } .list { overflow: visible; min-height: calc(100% - 62px); padding-bottom: 0; }
    footer { position: sticky; bottom: 0; background: var(--surface); z-index: 1; }
  }
</style>
