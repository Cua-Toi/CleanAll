<script lang="ts">
  import { onMount, tick } from 'svelte'
  import Clean from './Clean.svelte'
  import Deep from './Deep.svelte'
  import History from './History.svelte'
  import Schedule from './Schedule.svelte'
  import SettingsPage from './Settings.svelte'
  import Usage from './Usage.svelte'
  import { locale, t } from './lib/i18n.svelte'
  import { store, type Page } from './lib/store.svelte'

  const nav: [Page, string][] = [['clean', /*t*/ 'Dọn dẹp'], ['deep', /*t*/ 'Quét sâu'], ['usage', /*t*/ 'Xem ổ đĩa'], ['schedule', /*t*/ 'Lịch tự động'], ['history', /*t*/ 'Lịch sử'], ['settings', /*t*/ 'Cài đặt']]
  onMount(() => void store.init())

  let later = $state(sessionStorage.getItem('access') === 'later')
  const noAccess = $derived(!!store.info && !store.info.access && !later)

  const media = matchMedia('(prefers-color-scheme: dark)')
  let systemDark = $state(media.matches)
  media.addEventListener('change', (e) => (systemDark = e.matches))
  $effect(() => {
    const t = store.info?.settings.theme ?? 'system'
    document.documentElement.dataset.theme = t === 'system' ? (systemDark ? 'dark' : 'light') : t
  })
  const on = $derived(store.info ? (['daily', 'weekly', 'monthly'] as const).filter((c) => store.info!.settings.schedule[c].enabled).length : 0)

  let toast = $state<HTMLElement>(), main = $state<HTMLElement>()
  // Nút vừa bấm hay biến mất theo việc nó làm. Con trỏ bàn phím không được rơi về đầu trang.
  $effect(() => {
    void store.job; void store.sweeping; void store.digging; void store.notice; void store.page
    void tick().then(() => {
      if ((document.activeElement !== document.body && document.activeElement !== main) || document.querySelector('dialog[open]')) return
      if (store.back && !store.job) { store.back = false; document.querySelector<HTMLElement>(`[data-row="${store.current}"] .nav`)?.focus() }
      if (document.activeElement === document.body) main?.focus({ preventScroll: true })
    })
  })
  // Danh sách tải lại chậm hơn một nhịp, nên đưa con trỏ tới Hoàn tác ngay chứ không đợi nút cũ biến mất.
  $effect(() => { if (store.notice?.undo) void tick().then(() => toast?.querySelector<HTMLElement>('.undo')?.focus()) })
  const kept = $derived(store.info?.settings.exclusions.length ?? 0)

  function key(e: KeyboardEvent) {
    const mod = locale.os === 'macOS' ? e.metaKey : e.ctrlKey
    if (e.key === 'F5' || (mod && e.key.toLowerCase() === 'r')) { e.preventDefault(); if (!document.querySelector('dialog[open]')) store.again() }
    if (mod && e.key.toLowerCase() === 'z' && store.notice?.undo && !(e.target as HTMLElement).matches('input[type=number]')) { e.preventDefault(); store.notice.undo() }
    if (mod && e.key >= '1' && e.key <= '6') { e.preventDefault(); store.go(nav[+e.key - 1]![0]) }
  }
</script>

<svelte:window onkeydown={key} />

{#if store.fatal}
  <main class="page"><h1>{t('CleanAll không khởi động được')}</h1><p>{store.fatal}</p><p>{t('Đóng cửa sổ rồi mở lại. Nếu vẫn lỗi, hãy tải lại bản CleanAll mới.')}</p></main>
{:else if store.info}
  <div class="shell" class:mac={locale.os === 'macOS'}>
    <nav aria-label={t('Trang')}>
      <ul>
        {#each nav as [id, name]}
          <li><button class:here={store.page === id} aria-current={store.page === id ? 'page' : undefined} onclick={() => store.go(id)}>{t(name)}
            {#if id === 'clean' && store.job && store.page !== 'clean'}<small class="n" role="status">{store.job === 'clean' ? t('Đang dọn {n}%', { n: store.percent }) : t('Đang quét')}</small>{/if}
            {#if id === 'deep' && store.page !== 'deep' && (store.digging || store.sweeping)}<small class="n" role="status">{store.sweeping ? t('Đang dọn {n}%', { n: store.sweepPercent }) : t('Đang quét')}</small>{/if}
            {#if id === 'schedule'}<small>{store.info.settingsError ? t('Đang tạm ngưng') : on ? t('{n} lịch đang bật', { n: on }) : t('Đang tắt')}</small>{/if}
            {#if id === 'usage' && store.looking && store.page !== 'usage'}<small role="status">{t('Đang đo {drive}', { drive: store.name(store.looking) })}</small>{/if}</button></li>
        {/each}
      </ul>
      {#if store.info.sandbox}<p class="sand">{t('Chế độ thử: chỉ làm việc trên thư mục giả.')}</p>{/if}
    </nav>
    {#if locale.os === 'macOS'}<div class="grip" aria-hidden="true"></div>{/if}
    <main bind:this={main} tabindex="-1" class:toasting={!!store.notice}>
      {#if store.info.settingsError}
        <div class="note" role="alert"><p>{t('File cài đặt bị hỏng, nên CleanAll không biết bạn đã giữ lại những gì và sẽ không xoá gì. Đặt lại sẽ đưa mọi cài đặt về ban đầu và tắt lịch tự động. CleanAll sẽ cố đọc lại danh sách luôn giữ lại, và cất file cũ để bạn xem.')}</p><button class="btn" onclick={() => store.reset()}>{t('Đặt lại cài đặt')}</button></div>
      {/if}
      {#if store.info.settings.keepLost && !store.info.settingsError}
        <div class="note" role="status"><p>{kept ? t('Đã đặt lại cài đặt. CleanAll đọc lại được {n} thư mục luôn giữ lại từ file cũ, nhưng có thể còn thiếu.', { n: kept }) : t('Đã đặt lại cài đặt. Danh sách luôn giữ lại đang trống.')} {t('Lịch tự động đã tắt và chưa mục nào được chọn, nên hãy xem lại danh sách này trước khi dọn.')}</p>
          <div class="two"><button class="btn" onclick={() => store.go('settings')}>{t('Xem danh sách')}</button><button class="btn" onclick={() => store.call((a) => a.OpenBroken())}>{t('Mở file cũ')}</button><button class="btn" onclick={() => store.saveSettings({ keepLost: false })}>{t('Đã xem')}</button></div></div>
      {/if}
      {#if noAccess && ['clean', 'deep', 'usage'].includes(store.page)}
        <div class="note soft" role="status"><p>{store.page === 'usage' ? t('macOS chưa cho CleanAll xem Tài liệu, Desktop, Tải xuống và dữ liệu riêng của các ứng dụng, nên những thư mục đó chỉ hiện là không đọc được. Muốn đo đủ, hãy bật CleanAll trong mục Quyền truy cập đầy đủ vào ổ đĩa (Full Disk Access) rồi mở lại ứng dụng.') : t('macOS chưa cho CleanAll xem Thùng rác, ổ ngoài và dự án trong Tài liệu, Desktop, Tải xuống. Phần còn lại vẫn dọn được. Muốn xem đủ, hãy bật CleanAll trong mục Quyền truy cập đầy đủ vào ổ đĩa (Full Disk Access) rồi mở lại ứng dụng.')}</p>
          <div class="two"><button class="btn" onclick={() => store.call((a) => a.OpenAccess())}>{t('Mở cài đặt quyền')}</button><button class="btn" onclick={() => { later = true; sessionStorage.setItem('access', 'later') }}>{t('Để sau')}</button></div></div>
      {/if}
      {#if store.error}
        <div class="note" role="alert"><p>{store.error}</p><button class="btn" onclick={() => (store.error = '')}>{t('Đóng')}</button></div>
      {/if}
      <div class="body">
        {#key store.info.settingsError}{#if store.page === 'clean'}<Clean />{:else if store.page === 'deep'}<Deep />{:else if store.page === 'usage'}<Usage />{:else if store.page === 'schedule'}<Schedule />{:else if store.page === 'history'}<History />{:else}<SettingsPage />{/if}{/key}
      </div>
      <div class="toast" role="status" bind:this={toast}>{#if store.notice}<div><p class="path" title={store.notice.path}>{store.notice.text}</p>{#if store.notice.undo}<button class="link undo" title={locale.os === 'macOS' ? '⌘Z' : 'Ctrl+Z'} onclick={() => store.notice?.undo?.()}>{t('Hoàn tác')}</button>{/if}<button class="link" onclick={() => (store.notice = null)}>{t('Đóng')}</button></div>{/if}</div>
    </main>
  </div>
{/if}

<style>
  .shell { display: grid; grid-template-columns: 168px 1fr; height: 100%; }
  nav { padding: 20px 10px; display: flex; flex-direction: column; justify-content: space-between; }
  nav button { display: block; width: 100%; padding: 8px 12px; border-radius: 6px; color: var(--soft); font-weight: 500; }
  nav button small { display: block; font-weight: 400; }
  nav button:hover { color: var(--ink); }
  nav .here { background: var(--surface); color: var(--ink); font-weight: 600; }
  .mac nav { padding-top: 54px; }
  .mac, .mac nav { --wails-draggable: drag; }
  .grip { position: absolute; inset: 0 0 auto 168px; height: 22px; z-index: 4; } /* thanh tiêu đề đã giấu, nên mép trên của trang thay nó làm chỗ kéo cửa sổ */
  .mac main, .mac button { --wails-draggable: no-drag; }
  .sand { margin: 0 12px; font-size: 12.5px; color: var(--warn-ink); }
  main { display: flex; flex-direction: column; min-width: 0; height: 100vh; background: var(--surface); border-radius: 10px 0 0 0; overflow: clip; }
  .body { flex: 1; min-height: 0; }
  main { position: relative; outline: none; }
  .toast { position: absolute; inset: auto 0 78px; display: flex; justify-content: center; padding: 0 24px; pointer-events: none; z-index: 5; }
  .toast div { display: flex; gap: 18px; align-items: baseline; max-width: 720px; padding: 11px 18px; border-radius: 8px; background: var(--ink); color: var(--surface); box-shadow: 0 8px 30px rgb(10 16 35 / 0.3); pointer-events: auto; }
  .toast p { flex: 1; }
  .toast .link { color: inherit !important; font-weight: 600; text-decoration: underline; text-underline-offset: 3px; white-space: nowrap; }
  .toasting :global(:is(.list, .page, aside)) { padding-bottom: 84px; }
  .two { display: flex; gap: 8px; }
  .note { display: flex; gap: 16px; align-items: center; justify-content: space-between; padding: 10px 28px; background: var(--warn); color: var(--warn-ink); }
  .note p { max-width: 75ch; user-select: text; }
  .note.soft { background: var(--sunken); color: var(--ink); }
  .two { flex: none; }
  @media (max-width: 760px) { .shell { grid-template-columns: 124px 1fr; } nav { padding-inline: 6px; } .note { flex-wrap: wrap; } }
  .note .btn { background: transparent; border: 1px solid currentColor; }
</style>
