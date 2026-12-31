<script lang="ts">
  import { cadenceName, cadences, size } from './lib/format'
  import { t } from './lib/i18n.svelte'
  import { store } from './lib/store.svelte'

  let w = $state(0) // chưa đo xong thì chưa vẽ, để không thấy thanh co giãn về đúng cỡ
  const MAX = 4
  // Một ổ thì vẽ thanh lớn nối xuống các nhịp. Nhiều ổ thì mỗi ổ một dòng, ổ nào không có gì để dọn mà quá đông thì gom lại.
  const disk = $derived(store.drives[0] ?? store.info!.disks[0]!)
  const shown = $derived(store.drives.length <= MAX ? store.drives : store.drives.filter((d) => d.system || store.driveBytes[d.root]).slice(0, MAX))
  const hidden = $derived(store.drives.length - shown.length)
  // Mỗi nhịp một thanh bằng nhau, phần tô đậm là tỉ lệ đang được chọn. Con số mới nói nhịp nào lớn hơn.
  const parts = $derived(cadences.map((c) => {
    const left = store.list.filter((r) => r.cadence === c && !store.cleaned[r.id])
    const sum = (rs: typeof left) => rs.reduce((a, r) => a + store.results[r.id]!.bytes, 0)
    return { c, bytes: sum(store.list.filter((r) => r.cadence === c)), picked: sum(left.filter((r) => store.chosen.includes(r))) }
  }).filter((p) => p.bytes > 0))
  const pct = (b: number) => (b / disk.total) * w
  const slice = $derived(store.foundBytes ? Math.max(6, pct(store.foundBytes)) : 0)
  const x = $derived(Math.max(0, w - pct(disk.free) - slice))
  const stops = $derived.by(() => {
    let at = 0
    return `linear-gradient(90deg, ${parts.map((p) => { const from = at; at += (p.bytes / (store.foundBytes || 1)) * 100; return `var(--${p.c}) ${from}% ${at}%` }).join(', ')})`
  })
</script>

<div class="lens" bind:clientWidth={w}>
  {#if w}
  {#if store.drives.length > 1}
    <ul class="drives" style:--cols={shown.length}>
      {#each shown as d (d.root)}
        {@const f = store.driveBytes[d.root] ?? { safe: 0, review: 0 }}
        <li>
          <b title={d.label || undefined}>{d.drive}</b>
          <span class="mini" aria-hidden="true"><i class="used" style:width="{Math.max(0, (d.total - d.free - f.safe - f.review) / d.total) * 100}%"></i>{#if f.safe}<i class="safe" style:width="{(f.safe / d.total) * 100}%"></i>{/if}{#if f.review}<i class="review" style:width="{(f.review / d.total) * 100}%"></i>{/if}</span>
          <span class="n free">{t('trống {free} trên {total}', { free: size(d.free), total: size(d.total) })}</span>
          <span class="n got">{#if f.safe}<i class="key safe"></i>{t('an toàn {size}', { size: size(f.safe) })}{/if}</span>
          <span class="n got">{#if f.review}<i class="key review"></i>{t('cân nhắc {size}', { size: size(f.review) })}{/if}</span>
        </li>
      {/each}
    </ul>
    {#if hidden}<p class="small more">{t('Còn {n} ổ khác không có gì để dọn.', { n: hidden })}</p>{/if}
  {:else}
  <div class="disk" role="img" aria-label={t('Ổ {drive} dung lượng {total}, đang trống {free}, có thể dọn {found}', { drive: disk.drive, total: size(disk.total), free: size(disk.free), found: size(store.foundBytes) })}>
    <span class="used" style:width="{x}px"><em>{t('Đang dùng')}</em></span><span class="found" style:width="{slice}px" style:background={stops}></span><span class="free">{#if w - x - slice > 100}<em>{t('Trống {size}', { size: size(disk.free) })}</em>{/if}</span>
  </div>
  {/if}
  {#if parts.length && store.drives.length === 1}
    <svg width={w} height="16" aria-hidden="true"><path d="M{x} 0 H{x + slice} C{x + slice} 11 {w} 5 {w} 16 H0 C0 5 {x} 11 {x} 0Z" /></svg>
    <div class="parts">
      {#each parts as p (p.c)}
        <div class="part {p.c}" title={t('Tìm thấy {found}, đang chọn {picked}', { found: size(p.bytes), picked: size(p.picked) })}>
          <div class="track"><i style:width="{(p.picked / p.bytes) * 100}%"></i></div>
          <p><b>{cadenceName(p.c)}</b> <span class="n">{size(p.bytes)}</span></p>
        </div>
      {/each}
    </div>
  {/if}
  {/if}
</div>

<style>
  .lens { width: 100%; min-height: 26px; }
  .disk { display: flex; height: 26px; border-radius: 5px; overflow: hidden; background: var(--free); box-shadow: inset 0 0 0 1px var(--line); }
  .disk span { transition: width 0.7s cubic-bezier(0.3, 0.7, 0.2, 1); flex: none; }
  .used { background: var(--used); }
  .used, .disk .free { display: flex; align-items: center; padding: 0 10px; font-size: 12.5px; white-space: nowrap; overflow: hidden; }
  .used { color: var(--on-used); }
  .disk .free { flex: 1; min-width: 0; justify-content: flex-end; color: var(--soft); }
  .drives { display: grid; grid-template-columns: minmax(28px, max-content) minmax(60px, 1fr) max-content max-content max-content; gap: 5px 16px; padding-bottom: 12px; }
  .drives li { display: grid; grid-column: 1 / -1; grid-template-columns: subgrid; align-items: center; font-size: 12.5px; }
  .drives b { font-weight: 600; max-width: 150px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .mini { display: flex; height: 12px; border-radius: 3px; overflow: hidden; background: var(--free); box-shadow: inset 0 0 0 1px var(--line); }
  .mini i { height: 100%; transition: width 0.7s cubic-bezier(0.3, 0.7, 0.2, 1); padding: 0; flex: none; }
  .safe { background: var(--act); }
  .review { background: repeating-linear-gradient(135deg, var(--act) 0 2px, var(--free) 2px 4px); }
  .key { display: inline-block; width: 10px; height: 10px; border-radius: 2px; margin-right: 6px; box-shadow: inset 0 0 0 1px var(--act); }
  .drives .free { color: var(--soft); text-align: right; }
  .drives .got { font-weight: 500; }
  .more { padding-bottom: 10px; }
  @media (max-width: 760px) {
    .drives { display: block; } .drives li { display: flex; flex-wrap: wrap; gap: 2px 14px; padding-bottom: 6px; } .mini { flex: 1 0 calc(100% - 60px); } .drives .got:empty { display: none; }
  }
  em { font-style: normal; }
  svg { display: block; }
  path { fill: var(--sunken); }
  .parts { display: flex; gap: 14px; background: var(--sunken); padding: 0 0 8px; border-radius: 0 0 5px 5px; }
  .part { flex: 1; min-width: 0; }
  .part p { padding: 6px 8px 0; font-size: 12.5px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .part b { font-weight: 600; }
  .track { height: 14px; border-radius: 3px; overflow: hidden; box-shadow: inset 0 0 0 2px var(--c); background: var(--surface); }
  .track i { display: block; height: 100%; background: var(--c); transition: width 0.3s; }
  .daily { --c: var(--daily); } .weekly { --c: var(--weekly); } .monthly { --c: var(--monthly); }
</style>
