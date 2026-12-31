<script lang="ts">
  import { size } from './lib/format'
  import { locale, t } from './lib/i18n.svelte'
  import { store } from './lib/store.svelte'
  import type { Patch, Settings } from './lib/types'

  const cur = $derived(store.info!.settings)
  let age = $state<number | null>(store.info!.settings.tempAgeDays)
  const ageOk = $derived(age !== null && Number.isInteger(age) && age >= 1 && age <= 30)
  let ok = $state(false)
  const themes = $derived<[Settings['theme'], string][]>([['system', t('Theo {os}', { os: locale.os })], ['light', t('Sáng')], ['dark', t('Tối')]])
  const langs = $derived<[Settings['language'], string][]>([['system', t('Theo {os}', { os: locale.os })], ['vi', 'Tiếng Việt'], ['en', 'English']])
  const never = $derived([t('Tài liệu, ảnh, video và file tải xuống. Riêng node_modules và bản build Rust cũ trong các thư mục đó thì chỉ xoá khi bạn tự chọn'), t('Mật khẩu, cookie, phiên đăng nhập và lịch sử duyệt web'), t('Tin nhắn, file nhận trong Zalo và lịch sử chat của các công cụ AI'),
    ...(locale.os === 'macOS' ? [t('Mail, Tin nhắn, Ảnh, iCloud và Chùm khoá của macOS'), t('Cache của Apple và mọi thứ ngoài thư mục cá nhân của bạn')] : [t('Registry, WinSxS và Prefetch của Windows')]),
    t('Dữ liệu Docker, máy ảo và kho pnpm'), t('Thư mục Temp của Claude, vì có thể chứa phiên đang làm dở'), t('Ổ mạng và ổ đám mây')])

  async function save(patch: Patch) { ok = false; ok = !!(await store.saveSettings(patch)) }
  async function add() {
    const p = await store.call((a) => a.PickFolder(t('Chọn thư mục luôn giữ lại')))
    ok = false
    if (p) ok = !!(await store.edit(p, true))
  }
  // Tắt ổ là bớt đi thứ được xoá, bật là thêm vào. Ô phải khớp với thứ đã lưu, kể cả khi backend từ chối.
  async function drive(root: string, box: HTMLInputElement) {
    const on = box.checked
    ok = false; ok = await store.setDrive(root, on)
    if (!ok) box.checked = !on
  }
</script>

{#snippet choose(id: string, name: string, options: [string, string][], value: string, pick: (v: any) => void)}
  <div class="seg" role="radiogroup" aria-labelledby={id}>{#each options as [v, label] (v)}<label class:on={value === v}><input class="vh" type="radio" {name} checked={value === v} onchange={() => pick(v)} />{label}</label>{/each}</div>
{/snippet}

<div class="page">
  <h1>{t('Cài đặt')}</h1>
  {#if store.info!.settingsError}<p class="lead">{t('Chưa đọc được cài đặt của bạn. Bấm Đặt lại cài đặt ở phía trên thì trang này mới dùng được.')}</p>{:else}
  <p class="small ok" aria-live="polite">{ok ? t('Đã lưu') : ''}&nbsp;</p>
  <section>
    <h2>{t('Ổ đĩa được quét')}</h2><p>{t('Tắt ổ nào thì CleanAll không quét và không xoá gì trên ổ đó, kể cả khi chạy theo lịch. Ổ mạng và ổ đám mây không bao giờ được quét.')}</p>
    <ul>
      {#each store.info!.disks as d (d.root)}
        <li class="drive"><label><input type="checkbox" class="sw" role="switch" checked={d.on} onchange={(e) => drive(d.root, e.currentTarget)} /><b>{d.drive}</b><span>{d.label}{d.system ? `${d.label ? ', ' : ''}${t('ổ hệ thống')}` : ''}</span></label><span class="small n">{t('trống {free} trên {total}', { free: size(d.free), total: size(d.total) })}</span></li>
      {/each}
    </ul>
  </section>
  <section>
    <h2>{t('Luôn giữ lại')}</h2><p>{t('CleanAll không bao giờ xoá gì trong các thư mục này, kể cả khi chạy theo lịch.')}</p>
    <ul>
      {#each cur.exclusions as p (p)}<li><span class="path">{p}</span><button class="link" aria-label={t('Bỏ {name}', { name: p })} onclick={() => store.drop(p)}>{t('Bỏ')}</button></li>{:else}<li class="small">{t('Chưa có thư mục nào.')}</li>{/each}
    </ul>
    <button class="btn" onclick={add}>{t('Thêm thư mục')}</button>
  </section>
  <section>
    <h2>{t('File tạm')}</h2>
    <p><label for="ageN">{t('Chỉ xoá file tạm không dùng tới trong')}</label> <input id="ageN" type="number" min="1" max="30" bind:value={age} aria-invalid={!ageOk} aria-describedby="ageM" onchange={() => { if (ageOk && age !== cur.tempAgeDays) void save({ tempAgeDays: age! }) }} /> {t('ngày.')} <span id="ageM" class="bad" role="status">{ageOk ? '' : t('Nhập số từ 1 đến 30. Vẫn đang dùng {n} ngày.', { n: cur.tempAgeDays })}</span></p>
  </section>
  <section>
    <h2>{t('Trước khi dọn')}</h2>
    <p><label class="chk"><input type="checkbox" checked={cur.askSafe} onchange={(e) => save({ askSafe: e.currentTarget.checked })} />{t('Hỏi lại cả khi chỉ dọn mục an toàn')}</label></p>
    <p class="small">{t('Mục cần cân nhắc thì luôn được hỏi lại. CleanAll xoá hẳn chứ không chuyển vào Thùng rác, vì để trong đó thì ổ đĩa vẫn đầy.')}</p>
  </section>
  <section class="pair">
    <div><h2 id="th">{t('Giao diện')}</h2>{@render choose('th', 'theme', themes, cur.theme, (v) => save({ theme: v }))}</div>
    <div><h2 id="la">{t('Ngôn ngữ')}</h2>{@render choose('la', 'lang', langs, cur.language, async (v) => { ok = false; ok = await store.setLanguage(v) })}</div>
  </section>
  <section>
    <h2>{t('Không bao giờ đụng tới')}</h2>
    <ul class="never">{#each never as x}<li>{x}</li>{/each}</ul>
  </section>
  <p class="small path">{t('CleanAll {version}. Cài đặt và nhật ký nằm trong {dir}. Ứng dụng không kết nối mạng và không gửi dữ liệu nào ra khỏi máy.', { version: store.info!.version, dir: store.info!.dataDir })}</p>
  {#if store.info!.home}<p class="small"><button class="link" onclick={() => store.call((a) => a.OpenHome())}>{t('Mở trang tải bản mới')}</button></p>{/if}
  {/if}
</div>

<style>
  .lead { color: var(--soft); margin-top: 6px; }
  .ok { padding-bottom: 8px; }
  section { padding: 16px 0 18px; border-top: 1px solid var(--line); }
  section > p { color: var(--soft); max-width: 68ch; }
  section ul { margin: 8px 0 10px; }
  section li { display: flex; justify-content: space-between; gap: 16px; padding: 5px 0; }
  .drive { align-items: center; }
  .drive label { display: flex; align-items: center; gap: 12px; cursor: pointer; min-width: 0; }
  .drive b { font-weight: 600; }
  .drive label span { color: var(--soft); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .never li { display: list-item; list-style: disc; margin-left: 18px; padding: 2px 0; }
  .chk { display: inline-flex; align-items: center; gap: 10px; color: var(--ink); cursor: pointer; padding: 4px 0; }
  #ageN { width: 64px; margin: 0 4px; }
  .pair { display: flex; flex-wrap: wrap; gap: 18px 48px; }
  .seg { display: inline-flex; margin-top: 8px; background: var(--sunken); border-radius: 7px; padding: 3px; }
  .seg label { position: relative; padding: 5px 14px; border-radius: 5px; cursor: pointer; white-space: nowrap; }
  .seg .on { background: var(--surface); font-weight: 600; }
  .seg label:focus-within { outline: 2px solid var(--weekly); }
</style>
