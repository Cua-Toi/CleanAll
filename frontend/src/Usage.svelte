<script lang="ts">
  import { tick } from 'svelte'
  import { num, shortDir, size, splitPath } from './lib/format'
  import { locale, t } from './lib/i18n.svelte'
  import { store } from './lib/store.svelte'
  import type { Disk, Entry, UsagePage } from './lib/types'

  let page = $state<UsagePage | null>(null), big = $state<Entry[]>([]), tab = $state<'dirs' | 'files'>('dirs')
  let list = $state<HTMLElement>(), wrap = $state<HTMLElement>()
  const disks = $derived(store.info!.disks)
  const disk = $derived(disks.find((d) => d.root === (store.viewed || store.looking)))
  const rows = $derived(tab === 'dirs' ? (page?.entries ?? []) : big)
  const top = $derived(rows[0]?.bytes || 1)
  const whole = $derived(page?.bytes || 1)
  const inRoot = $derived(!!page && !!disk && page.path === disk.root)
  const used = $derived(disk ? disk.total - disk.free : 0)
  // Đường dẫn dạng bấm được, tính từ gốc ổ.
  const crumbs = $derived.by(() => {
    if (!page || !disk) return []
    const sep = page.path.includes('\\') ? '\\' : '/', out: [string, string][] = [[disk.drive, disk.root]]
    let at = disk.root
    for (const part of page.path.slice(disk.root.length).split(sep).filter(Boolean)) { at += (at.endsWith(sep) ? '' : sep) + part; out.push([part, at]) }
    return out
  })
  const cut = $derived(crumbs.length > 5 ? [crumbs[0]!, ...crumbs.slice(-3)] : crumbs)

  $effect(() => {
    const root = store.viewed
    page = null; big = []
    if (!root) return
    void open(root, false)
    void store.quiet((a) => a.GetBigFiles()).then((b) => { if (b) big = b })
  })
  async function open(path: string, focus = true) {
    const p = await store.call((a) => a.GetUsage(path))
    if (!p) return
    page = p
    await tick()
    list?.scrollTo(0, 0); wrap?.scrollTo(0, 0) // cửa sổ thấp thì cả trang cuộn thay cho danh sách
    if (focus) list?.querySelector<HTMLElement>('.go, .link')?.focus()
  }
  const up = () => { if (crumbs.length > 1) void open(crumbs[crumbs.length - 2]![1]) }
  function key(e: KeyboardEvent) {
    if (tab !== 'dirs' || !page) return
    if (e.key === 'Backspace' || (e.key === 'ArrowUp' && (e.altKey || e.metaKey))) { e.preventDefault(); up() }
  }
  const fill = (d: Disk) => ((d.total - d.free) / d.total) * 100
</script>

<svelte:window onkeydown={key} />

<div class="wrap" bind:this={wrap}>
  <header>
    <h1>{t('Xem ổ đĩa')}</h1>
    <p class="lead">{t('Xem thư mục và file nào chiếm nhiều chỗ nhất. Trang này chỉ đo chứ không xoá gì: thấy thứ không cần nữa thì mở vị trí của nó rồi tự xoá.')}</p>
    <ul class="disks">
      {#each disks as d (d.root)}
        <li class:on={disk?.root === d.root}>
          <button disabled={!!store.looking} onclick={() => store.look(d)} aria-label={t('Xem ổ {drive}, trống {free} trên {total}', { drive: d.drive, free: size(d.free), total: size(d.total) })}>
            <span class="t"><b>{d.drive}</b> <small>{d.label}</small></span>
            <span class="mini"><i style:width="{fill(d)}%"></i></span>
            <small class="n">{t('trống {free} trên {total}', { free: size(d.free), total: size(d.total) })}</small>
          </button>
        </li>
      {/each}
    </ul>
  </header>

  {#if store.looking && disk}
    <div class="state">
      <h2>{t('Đang đo {drive}', { drive: disk.drive })}</h2>
      <p class="n" role="status">{t('Đã xem {n} file, {size}.', { n: num(store.looked.files), size: size(store.looked.bytes) })}</p>
      <div class="bar" role="progressbar" aria-label={t('Tiến độ đo')} aria-valuemin="0" aria-valuemax="100" aria-valuenow={Math.min(99, Math.round((store.looked.bytes / used) * 100))}><span style:width="{Math.min(99, (store.looked.bytes / used) * 100)}%"></span></div>
      <button class="btn" onclick={() => store.call((a) => a.CancelUsage())}>{t('Dừng')}</button>
    </div>
  {:else if store.lookError}
    <div class="state"><p>{store.lookError}</p></div>
  {:else if !page}
    <div class="state"><p>{t('Chọn một ổ ở trên để đo. Ổ nhiều file có thể mất vài phút, bạn cứ sang trang khác trong lúc chờ.')}</p></div>
  {:else}
    <div class="tools">
      <div class="seg" role="tablist">
        <button role="tab" aria-selected={tab === 'dirs'} class:on={tab === 'dirs'} onclick={() => (tab = 'dirs')}>{t('Theo thư mục')}</button>
        <button role="tab" aria-selected={tab === 'files'} class:on={tab === 'files'} onclick={() => (tab = 'files')}>{t('{n} file lớn nhất', { n: big.length })}</button>
      </div>
      {#if tab === 'dirs'}
        <nav aria-label={t('Đường dẫn')}>
          {#each cut as [name, path], i (path)}
            {#if i}<span aria-hidden="true">{locale.os === 'macOS' ? '/' : '\\'}</span>{/if}{#if i === 1 && cut.length < crumbs.length}<span>…</span><span aria-hidden="true">{locale.os === 'macOS' ? '/' : '\\'}</span>{/if}
            {#if i === cut.length - 1}<b aria-current="page">{name}</b>{:else}<button class="link" onclick={() => open(path)}>{name}</button>{/if}
          {/each}
        </nav>
        <span class="n sum">{size(page.bytes)}</span>
      {/if}
    </div>
    {#if store.viewPart && disk}<p class="part" role="status">{t('Bạn đã dừng giữa chừng nên các con số dưới đây còn thiếu.')} <button class="link" onclick={() => store.look(disk!)}>{t('Đo lại cho đủ')}</button></p>{/if}
    <ul class="list" bind:this={list}>
      {#each rows as e (e.path)}
        {@const [dir] = splitPath(e.path)}
        <li>
          <span class="weigh" style:width="{(e.bytes / top) * 100}%"></span>
          {#if e.dir && !e.denied && !(e.part && !e.files)}<button class="go" onclick={() => open(e.path)}><span class="name">{e.name}</span><small>{t('{n} file', { n: num(e.files) })}{e.part ? `, ${t('chưa đo hết')}` : ''}</small></button>
          {:else}<span class="go"><span class="name path" class:dir={e.dir}>{e.name}</span><small title={dir}>{e.denied ? t('Không đọc được') : e.part ? t('chưa đo hết') : tab === 'files' ? shortDir(dir, 70) : ''}</small></span>{/if}
          <b class="n">{size(e.bytes)}</b>{#if tab === 'dirs' && !page.part}<span class="n pc">{Math.round((e.bytes / whole) * 100) || '<1'}%</span>{/if}
          <button class="link" aria-label={t('Mở vị trí {name}', { name: e.name })} onclick={() => store.call((a) => a.RevealUsage(e.path))}>{t('Mở vị trí')}</button>
        </li>
      {:else}<li class="small none">{t('Thư mục này trống.')}</li>{/each}
      {#if tab === 'dirs' && page.total > rows.length}<li class="small none">{t('Chỉ hiện {n} mục lớn nhất trên {total}.', { n: num(rows.length), total: num(page.total) })}</li>{/if}
      {#if tab === 'dirs' && inRoot && !store.viewPart && used - page.bytes > used * 0.01}
        <li class="small none">{page.denied ? t('Còn {size} đang dùng mà CleanAll không đo được: phần hệ điều hành giữ riêng, bản sao lưu và {n} thư mục không cho đọc.', { size: size(used - page.bytes), n: num(page.denied) }) : t('Còn {size} đang dùng mà CleanAll không đo được: phần hệ điều hành giữ riêng và bản sao lưu.', { size: size(used - page.bytes) })}</li>
      {/if}
    </ul>
  {/if}
</div>

<style>
  .wrap { height: 100%; display: flex; flex-direction: column; --side: max(32px, calc((100% - 920px) / 2)); }
  header { padding: 26px var(--side) 14px; }
  .lead { color: var(--soft); margin-top: 6px; max-width: 72ch; }
  .disks { display: grid; grid-template-columns: repeat(auto-fill, minmax(190px, 1fr)); gap: 10px; margin-top: 14px; max-height: 172px; overflow-y: auto; padding: 2px; }
  .disks button { display: grid; gap: 5px; width: 100%; padding: 10px 12px; border-radius: 7px; background: var(--ground); }
  .disks button:hover:not(:disabled) { background: var(--sunken); }
  .disks button:disabled { opacity: 0.6; }
  .disks .on button { box-shadow: inset 0 0 0 2px var(--act); opacity: 1; }
  .t { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .t b { font-weight: 600; }
  .mini { display: block; height: 8px; border-radius: 3px; background: var(--free); overflow: hidden; box-shadow: inset 0 0 0 1px var(--line); }
  .mini i { display: block; height: 100%; background: var(--used); }
  .state { padding: 24px var(--side); display: grid; gap: 12px; justify-items: start; color: var(--soft); max-width: 100%; }
  .state h2 { color: var(--ink); }
  .bar { width: min(460px, 100%); height: 10px; border-radius: 5px; background: var(--sunken); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--act); transition: width 0.2s linear; }
  .tools { display: flex; align-items: center; gap: 18px; padding: 4px var(--side) 10px; min-height: 48px; }
  .seg { display: inline-flex; background: var(--sunken); border-radius: 7px; padding: 3px; flex: none; }
  .seg button { padding: 4px 12px; border-radius: 5px; white-space: nowrap; }
  .seg .on { background: var(--surface); font-weight: 600; }
  nav { flex: 1; min-width: 0; display: flex; align-items: baseline; gap: 5px; white-space: nowrap; overflow: hidden; }
  nav > * { flex: none; }
  nav b { font-weight: 600; flex: 0 1 auto; overflow: hidden; text-overflow: ellipsis; }
  nav span { color: var(--soft); }
  .sum { font-weight: 600; }
  .list { flex: 1; min-height: 0; overflow-y: auto; padding: 0 var(--side) 28px; }
  li { position: relative; }
  .list li { display: flex; align-items: center; gap: 14px; border-radius: 5px; padding: 0 10px; min-height: 36px; margin-bottom: 2px; }
  .list li:hover { background: var(--ground); }
  .weigh { position: absolute; inset: 0 auto 0 0; background: var(--pick); border-radius: 5px; }
  .list li > :not(.weigh) { position: relative; }
  .go { flex: 1; min-width: 0; display: flex; align-items: baseline; gap: 12px; padding: 7px 0; }
  .go small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .name { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  button.go .name { font-weight: 500; }
  button.go:hover .name { text-decoration: underline; text-underline-offset: 3px; }
  .list b { font-weight: 500; }
  .pc { width: 40px; text-align: right; font-size: 12.5px; color: var(--soft); }
  .part { margin: 0 var(--side) 10px; padding: 8px 12px; border-radius: 6px; background: var(--warn); color: var(--warn-ink); }
  .part .link { color: inherit !important; text-decoration: underline; text-underline-offset: 3px; }
  @media (max-height: 640px) { .wrap { overflow-y: auto; } .list { flex: none; overflow: visible; } }
  .list .none { padding: 12px 10px; }
</style>
