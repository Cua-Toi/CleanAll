<script lang="ts">
  import { tick } from 'svelte'
  import { days, num, shortDir, size, splitPath } from './lib/format'
  import { t } from './lib/i18n.svelte'
  import { store } from './lib/store.svelte'
  import type { Unit } from './lib/types'

  let { narrow }: { narrow: boolean } = $props()
  let box = $state<HTMLElement>(), wide = $state(280)
  let units = $state<Unit[]>([]), total = $state(0), loading = $state(false)
  const rule = $derived(store.info!.rules.find((r) => r.id === store.current))
  const res = $derived(store.current ? store.results[store.current] : undefined)
  $effect(() => {
    const id = store.current, n = res?.count // đọc cả hai để tải lại khi kết quả đổi
    if (!id || n === undefined) { units = []; total = 0; return }
    let alive = true
    loading = true
    void store.quiet((a) => a.GetUnits(id)).then((p) => { if (alive && p) { units = p.units; total = p.total } if (alive) loading = false })
    return () => { alive = false }
  })
  async function close() {
    const id = store.current
    store.current = null
    await tick() // danh sách phải hết bị khoá thì mới nhận lại con trỏ được
    if (narrow && id) document.querySelector<HTMLElement>(`[data-row="${id}"] .nav`)?.focus() // trả con trỏ về nơi đã mở
  }
  // Lớp trượt che danh sách nên con trỏ bàn phím phải đi theo.
  $effect(() => { if (narrow && store.current && box) box.querySelector<HTMLElement>('.x')?.focus() })
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Escape' && !document.querySelector('dialog[open]')) close() }} />

{#if narrow && rule}<button class="veil" tabindex="-1" aria-label={t('Đóng chi tiết')} onclick={close}></button>{/if}
{#if rule && res}
  <aside bind:this={box} aria-label={t('Chi tiết {name}', { name: rule.name })}>
    <div class="top"><h2>{rule.name}</h2><button class="btn x" onclick={close} aria-label={t('Đóng chi tiết')}>{t('Đóng')}</button></div>
    {#if res.blockedBy}<p class="warn">{t('Hãy đóng {app} rồi bấm Quét lại để dọn mục này.', { app: t(res.blockedBy) })}</p>{/if}
    {#if res.needsAdmin}<p class="warn">{t('Mục này thuộc về Windows nên cần quyền quản trị.')}</p>{/if}
    <h3>{t('Là gì')}</h3><p>{rule.what}</p>
    <h3>{t('Xoá thì sao')}</h3><p>{rule.effect}</p>
    <h3 class="n">{t('{n} mục, {size}', { n: num(total), size: size(res.bytes) })}</h3>
    {#if res.fresh || res.partial}
      <p class="small">{#if res.fresh}{rule.ageDays ? t('Giữ lại {n} mục còn mới (dưới {age}).', { n: num(res.fresh), age: days(rule.ageDays) }) : t('Giữ lại {n} mục còn mới.', { n: num(res.fresh) })}{/if} {#if res.partial}{t('Bỏ qua vài chỗ CleanAll không được phép đọc.')}{/if}</p>
    {/if}
    <ul aria-busy={loading} bind:clientWidth={wide}>
      {#each units as u (u.path)}
        {@const [dir, base] = splitPath(u.label || u.path)}
        {@const plain = u.name && !u.name.includes(base)}
        <li>
          <div class="u"><span class="path" title={u.label || u.path}>{u.name || base}</span><b class="n">{size(u.bytes)}</b></div>
          <div class="dir" title={dir}>{shortDir(plain ? dir + base : dir, Math.floor(wide / 7.2))}</div>
          <div class="acts"><button class="link" onclick={() => store.call((a) => a.Reveal(rule.id, u.path))}>{t('Mở vị trí')}</button><button class="link" disabled={store.job !== '' || store.held || !!store.info!.settingsError} onclick={() => store.exclude(u.path)}>{t('Luôn giữ lại')}</button></div>
        </li>
      {/each}
    </ul>
    {#if total > units.length}<p class="small">{t('Chỉ hiện {n} mục lớn nhất. Nhật ký sau khi dọn có đủ danh sách.', { n: num(units.length) })}</p>{/if}
  </aside>
{:else}
  <aside class="empty"><p>{t('Bấm vào một mục để xem nó là gì và gồm những file nào.')}</p></aside>
{/if}

<style>
  aside { background: var(--ground); padding: 22px 20px; overflow-y: auto; min-height: 0; }
  .top { display: flex; justify-content: space-between; align-items: start; gap: 10px; }
  .x { display: none; }
  h3 { margin-top: 16px; }
  aside > p { color: var(--soft); }
  .warn { background: var(--warn); color: var(--warn-ink) !important; padding: 8px 12px; border-radius: 6px; margin-top: 12px; }
  ul { margin: 6px 0 10px; }
  li { padding: 8px 0; border-top: 1px solid var(--line); }
  .u { display: flex; justify-content: space-between; gap: 10px; }
  .u b { font-weight: 500; }
  .u .path { display: -webkit-box; -webkit-box-orient: vertical; -webkit-line-clamp: 2; line-clamp: 2; overflow: hidden; }
  .dir { font-size: 12.5px; color: var(--soft); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .acts { display: flex; gap: 16px; font-size: 12.5px; padding-top: 2px; }
  .empty { display: grid; place-items: center; }
  .empty p { max-width: 24ch; text-align: center; }
  .veil { position: absolute; inset: 0 0 63px 0; background: rgb(15 22 42 / 0.35); z-index: 2; cursor: default; }
  @media (max-width: 1040px) {
    aside { position: absolute; inset: 0 0 63px auto; width: min(380px, 92%); box-shadow: -10px 0 40px rgb(10 16 35 / 0.25); z-index: 3; }
    .x { display: block; }
    .empty { display: none; }
  }
</style>
