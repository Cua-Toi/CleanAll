<script lang="ts">
  import { cap, num, size, when } from './lib/format'
  import { t } from './lib/i18n.svelte'
  import { store } from './lib/store.svelte'
  import type { Run } from './lib/types'

  let runs = $state<Run[] | null>(null)
  $effect(() => { void store.runs; void store.quiet((a) => a.GetHistory()).then((h) => (runs = h ?? runs ?? [])) })
  const month = $derived((runs ?? []).filter((r) => Date.now() - +new Date(r.started) < 30 * 864e5).reduce((a, r) => a + r.bytes + (r.trashed ?? 0), 0))
  const run = { manual: /*t*/ 'Bạn bấm dọn', deep: /*t*/ 'Bạn dọn từ Quét sâu', daily: /*t*/ 'Lịch hàng ngày', weekly: /*t*/ 'Lịch hàng tuần', monthly: /*t*/ 'Lịch hàng tháng' }
  const split = (r: Run) => { const on = Object.entries(r.drives ?? {}).filter(([, n]) => n > 0); return on.length > 1 ? on.map(([d, n]) => `${store.name(d)} ${size(n)}`).join(', ') : '' }
  const nameOf = (id: string) => [...store.info!.rules, ...store.info!.deepRules].find((r) => r.id === id)?.name ?? id
</script>

<div class="page">
  <h1>{t('Lịch sử')}</h1>
  {#if store.job === 'clean' && store.progress}<p class="lead n" role="status">{t('Đang dọn {n}%, đã lấy lại {size}. Lượt này sẽ hiện ở đây khi xong.', { n: store.percent, size: size(store.progress.bytes) })}</p>{/if}
  {#if runs && !runs.length}
    {#if !store.job}<p class="lead">{t('Chưa có lượt dọn nào. Mỗi lần dọn, tay hay tự động, sẽ được ghi lại ở đây kèm danh sách từng file đã xoá.')}</p>{/if}
  {:else if runs}
    <p class="lead">{t('Đã dọn {size} trong 30 ngày qua. Thứ đã xoá hẳn thì không khôi phục được, còn file vào Thùng rác thì lấy lại được cho tới khi bạn làm trống. Nhật ký ghi đủ đường dẫn và dung lượng của từng file.', { size: size(month) })}</p>
    <ul>
      {#each runs as r, i (i)}
        <li><details>
          <summary><span class="w">{cap(when(r.started))}</span><span class="small">{t(run[r.trigger])}{r.cancelled ? t(', dừng giữa chừng') : ''}</span><b class="n" class:bad={r.failed}>{r.failed ? t('Không dọn được') : size(r.bytes || r.trashed || 0)}</b></summary>
          {#if r.note}<p class="small">{t(r.note)}</p>{/if}
          {#if r.trashed}<p class="small">{t('{size} của lượt này được đưa vào Thùng rác.', { size: size(r.trashed) })}</p>{/if}
          {#if split(r)}<p class="small n">{split(r)}</p>{/if}
          {#if r.items.length}
            <table><thead class="vh"><tr><th>{t('Mục')}</th><th>{t('Giữ lại')}</th><th>{t('Đã xoá')}</th></tr></thead><tbody>
              {#each r.items as x (x.id)}<tr><td>{nameOf(x.id)}</td><td class="small">{x.skipped ? t('Giữ lại {n} mục: {list}', { n: num(x.skipped), list: t(x.reason) }) : ''}</td><td class="n r">{size(x.bytes || x.trashed || 0)}</td></tr>{/each}
            </tbody></table>
          {:else if !r.note}<p class="small">{t('Không có gì để dọn.')}</p>{/if}
          {#if r.hasLog}<button class="link" onclick={() => store.call((a) => a.OpenLog(r.id))}>{t('Mở nhật ký từng file')}</button>{/if}
        </details></li>
      {/each}
    </ul>
  {/if}
</div>

<style>
  .lead { color: var(--soft); margin: 6px 0 18px; max-width: 68ch; }
  li { border-top: 1px solid var(--line); }
  summary { display: flex; align-items: baseline; gap: 14px; padding: 11px 4px; cursor: pointer; list-style: none; }
  summary::before { content: ''; align-self: center; width: 6px; height: 6px; border: solid var(--soft); border-width: 0 1.5px 1.5px 0; transform: rotate(-45deg); transition: transform 0.15s; }
  details[open] summary::before { transform: rotate(45deg); }
  .w { font-weight: 500; }
  summary .small { flex: 1; }
  summary b { font-weight: 600; }
  details > :not(summary) { margin: 0 4px 12px 24px; }
  table { width: calc(100% - 28px); border-collapse: collapse; }
  td { padding: 4px 12px 4px 0; vertical-align: baseline; }
  td.r { text-align: right; padding-right: 0; }
</style>
