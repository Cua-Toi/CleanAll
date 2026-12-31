<script lang="ts">
  import { ago, groupBy, num, shortDir, size, splitPath } from './lib/format'
  import { locale, t } from './lib/i18n.svelte'
  import { store } from './lib/store.svelte'
  import type { DeepItem, Kind } from './lib/types'

  const kinds: [Kind, string, string][] = [
    ['build', /*t*/ 'Bản build và thư viện', /*t*/ 'Tạo lại được từ mã nguồn, nên sẽ bị xoá hẳn. Dự án bạn đang làm thì lần chạy tới phải build hoặc cài lại.'],
    ['dev', /*t*/ 'Docker và máy ảo điện thoại', /*t*/ 'Không thấy dấu hiệu dùng trong 10 ngày qua. Bị xoá hẳn chứ không vào Thùng rác. Volume, container và máy ảo có thể chứa dữ liệu của bạn, nên hãy xem kỹ.'],
    ['setup', /*t*/ 'Bộ cài và bản cũ', /*t*/ 'Phần mềm đã cài vẫn chạy khi không còn bộ cài. Bản cũ là bản đã có bản mới hơn nằm ngay cạnh.'],
    ['dup', /*t*/ 'File trùng', /*t*/ 'Mỗi nhóm là những file giống hệt nhau từng byte. CleanAll luôn giữ lại ít nhất một bản. Nhóm có bản trong thư mục sao lưu thì bạn phải tự chọn.'],
    ['zip', /*t*/ 'File nén đã giải nén', /*t*/ 'Mọi file bên trong đều đã có sẵn ngay cạnh file nén, nội dung giống hệt.'],
    ['backup', /*t*/ 'Bản sao lưu', /*t*/ 'File và thư mục mang dấu hiệu là bản sao lưu, từ 5 MB, dù mới hay cũ. Có thể là bản duy nhất còn giữ dữ liệu của bạn, nên CleanAll không gợi ý xoá mục nào.'],
    ['big', /*t*/ 'File lớn để lâu', /*t*/ 'Từ 500 MB và không đổi gì trong 180 ngày. Có thể là phim, bản sao lưu hay máy ảo, nên hãy xem kỹ.'],
    ['log', /*t*/ 'Nhật ký và file tải dở', /*t*/ 'Nhật ký, bản ghi lỗi từ 10 MB và phần tải chưa xong, để yên hơn 7 ngày.'],
  ]
  const deep = $derived(store.deep)
  const sum = (xs: DeepItem[]) => xs.reduce((a, x) => a + x.bytes, 0)
  /** Dọn hết một nhóm trùng thì vẫn còn một bản, nên bản đó không tính là lấy lại được. */
  const worth = (xs: DeepItem[]) => { const one = new Map<string, number>(); for (const x of xs) if (x.group) one.set(x.group, x.bytes); return sum(xs) - [...one.values()].reduce((a, n) => a + n, 0) }
  const groups = $derived(kinds.map(([id, name, about]) => { const items = store.dug.filter((x) => x.kind === id); return { id, name, about, items, bytes: worth(items), chosen: sum(items.filter((x) => store.deepPicked[x.id])) } }).filter((g) => g.items.length))
  const total = $derived(kinds.reduce((a, [id]) => a + worth(store.dug.filter((x) => x.kind === id && !x.inside)), 0)) // thứ nằm trong một thư mục sao lưu đã tính ở đó rồi
  const top = $derived(Math.max(1, ...groups.map((g) => g.bytes)))
  const places = $derived(groups.reduce((a, g) => a + g.items.length, 0))
  let want = $state<Kind | ''>(''), find = $state(''), order = $state<'size' | 'old'>('size'), limit = $state(200)
  const here = $derived(groups.find((g) => g.id === want) ?? groups[0])
  $effect(() => { void here?.id; void find; void order; limit = 200 })

  const rows = $derived.by(() => {
    if (!here) return []
    const q = find.trim().toLowerCase(), by = order === 'size' ? (a: DeepItem, b: DeepItem) => b.bytes - a.bytes : (a: DeepItem, b: DeepItem) => +new Date(a.newest) - +new Date(b.newest)
    let xs = here.items
    if (q) {
      const hit = (x: DeepItem) => (x.name + '\n' + x.path + '\n' + ruleOf(x)).toLowerCase().includes(q)
      const g = new Set(xs.filter((x) => x.group && hit(x)).map((x) => x.group)) // cả nhóm trùng đi cùng nhau
      xs = xs.filter((x) => (x.group ? g.has(x.group) : hit(x)))
    }
    if (here.id !== 'dup') return [...xs].sort(by)
    const all = groupBy(xs, (x) => x.group), key = (g: DeepItem[]) => [...g].sort(by)[0]!
    return [...all.values()].sort((a, b) => order === 'size' ? worth(b) - worth(a) : by(key(a), key(b))).flatMap((g) => [...g].sort((a, b) => Number(b.keep) - Number(a.keep)))
  })
  const saved = $derived(new Set(store.dug.filter((x) => x.backup && x.group).map((x) => x.group))) // xoá bản gốc hay bản sao lưu là việc người dùng phải tự quyết
  const usable = $derived(rows.filter((x) => !x.locked && (x.kind !== 'backup' || x.newer) && !(x.group && (x.keep || saved.has(x.group)))))
  const unseen = $derived.by(() => { const seen = new Set(rows.map((x) => x.id)); return (here?.items ?? []).filter((x) => store.deepPicked[x.id] && !x.locked && !seen.has(x.id)) })
  const allOn = $derived(usable.length > 0 && usable.every((x) => store.deepPicked[x.id] || store.deepPicked[x.inside]))
  const hinted = $derived(store.dug.filter((x) => x.pick && !x.locked)), hintedOn = $derived(hinted.every((x) => store.deepPicked[x.id] || store.deepPicked[x.inside]))
  const chosen = $derived(store.deepChosen), chosenBytes = $derived(sum(chosen))
  const builds = $derived(chosen.filter((x) => x.kind === 'build')), devs = $derived(chosen.filter((x) => x.kind === 'dev')), files = $derived(chosen.filter((x) => x.kind !== 'build' && x.kind !== 'dev'))
  const hard = $derived(builds.length + devs.length > 0)
  /** Những thứ mang dữ liệu mà không nơi nào khác có. */
  const precious = ['d-dvol', 'd-dcon', 'd-simdev', 'd-avd', 'd-backup']
  const byRule = $derived([...groupBy(chosen, (x) => x.rule)].map(([id, xs]) => ({ rule: store.info!.deepRules.find((r) => r.id === id)!, n: xs.length, bytes: sum(xs), names: [...xs].sort((a, b) => b.bytes - a.bytes).slice(0, precious.includes(id) ? xs.length : 3).map((x) => x.name).join(', ') + (xs.length > 3 && !precious.includes(id) ? t(' và {n} mục khác', { n: num(xs.length - 3) }) : '') })).sort((a, b) => b.bytes - a.bytes))
  const ruleOf = (x: DeepItem) => store.info!.deepRules.find((r) => r.id === x.rule)?.name ?? ''
  const why = (x: DeepItem) => [
    x.kind === 'build' || x.kind === 'log' || x.kind === 'dev' ? ruleOf(x) : '',
    x.newer && (x.kind === 'backup' ? t('Đã có bản mới hơn ngay cạnh') : t('Đã có bản {v} ngay cạnh', { v: x.newer })),
    x.kind === 'backup' && x.dir && t('Cả thư mục, {n} file', { n: num(x.files) }),
    x.where && t('Đã giải nén ra {name}', { name: splitPath(x.where)[1] }),
    (x.kind === 'setup' || x.kind === 'backup') && x.count > 1 && t('Gồm {n} file', { n: num(x.count) }),
    x.backup && t('Trong thư mục sao lưu'),
    x.inside && t('Nằm trong bản sao lưu {name}', { name: store.dug.find((y) => y.id === x.inside)?.name ?? '' }),
  ].filter(Boolean).join(', ')
  /** Bản cuối cùng chưa bị chọn của một nhóm trùng thì không chọn được nữa. */
  const alone = (x: DeepItem) => !!x.group && !store.deepPicked[x.id] && !store.dug.some((y) => y.group === x.group && y.id !== x.id && !store.deepPicked[y.id] && !store.deepPicked[y.inside])
  /** Image, volume hay ảnh hệ điều hành chỉ xoá được cùng các container, máy ảo đang giữ nó: chọn thì chọn cả, bỏ thì bỏ cả. */
  const pick = (xs: DeepItem[], on: boolean) => {
    const drop = (x: DeepItem) => {
      store.deepPicked[x.id] = false; delete store.along[x.id]
      for (const n of x.needs ?? []) if (store.along[n] && !store.dug.some((y) => store.deepPicked[y.id] && y.needs?.includes(n))) drop(store.dug.find((y) => y.id === n)!)
    }
    const many = xs.length > 1
    for (const x of xs) {
      if (on) {
        if (many && store.deepPicked[x.inside]) continue // cả thư mục sao lưu chứa nó đã được chọn
        store.deepPicked[x.id] = !alone(x); delete store.along[x.id]
        if (store.deepPicked[x.id]) for (const y of store.dug) if (store.deepPicked[y.id] && (y.id === x.inside || y.inside === x.id)) drop(y) // cả thư mục hoặc thứ bên trong, không phải cả hai
        if (x.kind === 'backup') for (const y of store.dug) if (y.group && store.deepPicked[y.id] && store.dug.every((z) => z.group !== y.group || store.deepPicked[z.id] || store.deepPicked[z.inside])) drop(y) // bản được giữ vừa đi theo thư mục
        for (const n of x.needs ?? []) if (!store.deepPicked[n]) { store.deepPicked[n] = true; store.along[n] = true }
      } else {
        drop(x)
        for (const y of store.dug) if (y.needs?.includes(x.id) && store.deepPicked[y.id]) drop(y)
      }
    }
  }

  /** Những gì Thùng rác không nhận nổi, theo từng ổ. */
  const spill = $derived.by(() => {
    const need = new Map<string, number>()
    for (const x of files) for (const [d, n] of Object.entries(x.drives)) need.set(d, (need.get(d) ?? 0) + n)
    return [...need].filter(([d, n]) => deep?.room[d] !== undefined && n > deep.room[d]!).map(([d]) => ({ drive: store.drives.find((x) => x.root === d)?.drive ?? d, room: deep!.room[d]! }))
  })
  const off = $derived(!store.drives.length)
  const canClean = $derived(chosen.length > 0 && !store.job && !store.sweeping && !store.digging && !store.info!.settingsError)
  const last = $derived(store.swept), boxed = $derived(locale.os === 'Windows' && !!last?.items.some((i) => i.count && /^d-(dcon|dimg|dvol|dcache)$/.test(i.id)))
  const skipped = $derived(last?.items.filter((i) => i.skipped > 0) ?? [])
  let dialog = $state<HTMLDialogElement>(), forever = $state(false), wide = $state(600)
  function start() { if (canClean && !dialog?.open) { forever = false; dialog?.showModal() } }
  function go() { dialog?.close(); void store.sweep(forever) }
</script>

<svelte:window onkeydown={(e) => { if (e.key === 'Enter' && (locale.os === 'macOS' ? e.metaKey : e.ctrlKey)) { e.preventDefault(); start() } }} />

<div class="wrap">
  <header>
    <div aria-live="polite">
      {#if store.sweeping}
        <h1 class="n">{t('Đang dọn, đã xong {size}', { size: size(store.sweeping.bytes) })}</h1>
        <p>{store.info!.deepRules.find((r) => r.id === store.sweeping!.id)?.name ?? ''}</p>
      {:else if store.digging}
        <h1>{store.digging.comparing ? t('Đang so nội dung các file cùng cỡ') : t('Đang xem từng thư mục trên {n} ổ', { n: store.drives.length })}</h1>
        <p class="n">{t('Đã xem {n} file, {size}. Quét không xoá gì, bạn cứ dùng máy hay sang trang khác.', { n: num(store.digging.files), size: size(store.digging.bytes) })}</p>
      {:else if last}
        <h1>{last.bytes > 0 || !last.trashed ? t(last.cancelled ? /*t*/ 'Đã dừng, lấy lại được {size}' : /*t*/ 'Đã lấy lại {size}', { size: size(last.bytes) }) : t('Đã đưa {size} vào Thùng rác', { size: size(last.trashed) })}</h1>
        <p>{#if last.trashed}{last.bytes > 0 ? t('Thêm {size} đang nằm trong Thùng rác.', { size: size(last.trashed) }) : ''} {t('Ổ đĩa chỉ trống ra khi bạn làm trống Thùng rác.')} <button class="link bin" onclick={() => store.call((a) => a.OpenTrash())}>{t('Mở Thùng rác')}</button>{/if}
          {#if skipped.length}{t('Giữ lại {n} mục: {list}', { n: num(last.skipped), list: skipped.slice(0, 2).map((i) => `${store.info!.deepRules.find((r) => r.id === i.id)?.name} (${t(i.reason)})`).join(', ') })}{skipped.length > 2 ? t(' và {n} nhóm khác', { n: skipped.length - 2 }) : ''}.{/if}
          {#if boxed}{t('Ổ ảo của Docker trên Windows không tự nhỏ lại, nên ổ đĩa chưa trống ra ngay. Docker sẽ dùng lại chỗ đó.')}{/if}
          {t(last.note)}
          {#if last.hasLog}<button class="link" onclick={() => store.call((a) => a.OpenLog(last.id))}>{t('Mở nhật ký từng file')}</button>{/if}</p>
      {:else if off}
        <h1>{t('Bạn đã tắt mọi ổ đĩa')}</h1>
        <p><button class="link" onclick={() => store.go('settings')}>{t('Bật lại ổ trong Cài đặt')}</button></p>
      {:else if !deep}
        <h1>{t('Quét sâu')}</h1>
        <p>{t('Đi hết mọi thư mục trên {list} để tìm những thứ trang Dọn dẹp không đụng tới. Bạn tự chọn từng mục, CleanAll không chọn sẵn gì.', { list: store.drives.map((d) => d.drive).join(', ') })}</p>
      {:else if !groups.length}
        <h1>{deep.part ? t('Bạn đã dừng quá sớm') : t('Không tìm thấy gì đáng dọn')}</h1>
        <p>{deep.part ? t('Chưa kịp tìm thấy gì. Hãy quét lại.') : t('Đã xem {n} file.', { n: num(deep.files) })}</p>
      {:else}
        <h1 class="n">{t('Có thể lấy lại tới {size}', { size: size(total) })}</h1>
        <p>{t('{n} mục trong {files} file đã xem.', { n: num(places), files: num(deep.files) })}
          {#if deep.part}{t('Bạn đã dừng giữa chừng nên danh sách còn thiếu.')}{/if}
          {#if hinted.length}{t('{size} nên dọn trước: bản cũ, bản sao thừa, nhật ký simulator và những thứ tải lại được.', { size: size(sum(hinted)) })} {#if !hintedOn}<button class="link" onclick={() => pick(hinted, true)}>{t('Chọn phần này')}</button>{/if}{/if}</p>
      {/if}
    </div>
    {#if !store.digging && !store.sweeping}{#each deep?.notes ?? [] as n, i (i)}<p>{n}</p>{/each}{/if}
    {#if !store.info!.access && !store.digging && !store.sweeping}<p>{t('macOS chưa cho CleanAll đọc Desktop, Tài liệu và Tải xuống, nên bộ cài và file trùng ở đó chưa được xét.')} <button class="link" onclick={() => store.call((a) => a.OpenAccess())}>{t('Mở cài đặt quyền')}</button></p>{/if}
    {#if store.digError}<p class="bad" role="alert">{store.digError}</p>{/if}
  </header>

  {#if store.digging}
    <div class="state">
      <div class="bar" class:busy={!store.digging.comparing} role="progressbar" aria-label={t('Tiến độ quét')} aria-valuemin="0" aria-valuemax="100" aria-valuenow={store.digging.comparing ? store.dugPercent : undefined}><span style:width="{store.digging.comparing ? store.dugPercent : 30}%"></span></div>
    </div>
  {:else if !deep && !off}
    <div class="state">
      <button class="btn main" disabled={store.job === 'clean'} onclick={() => store.dig()}>{t('Quét toàn bộ ổ đĩa')}</button>
      <dl>{#each kinds as [id, name, about] (id)}<dt>{t(name)}</dt><dd>{t(about)}</dd>{/each}</dl>
    </div>
  {:else if here}
    <div class="panes" inert={!!store.sweeping}>
      <nav aria-label={t('Nhóm')}>
        {#each groups as g (g.id)}
          <button class:here={here.id === g.id} aria-current={here.id === g.id ? 'true' : undefined} onclick={() => (want = g.id)}>
            <span class="k"><b>{t(g.name)}</b><b class="n">{size(g.bytes)}</b></span>
            <span class="mini"><i style:width="{(g.bytes / top) * 100}%"></i></span>
            <small class="n">{t('{n} mục', { n: num(g.items.length) })}{g.chosen ? `, ${t('đang chọn {size}', { size: size(g.chosen) })}` : ''}</small>
          </button>
        {/each}
      </nav>
      <section aria-label={t(here.name)}>
        <p class="about">{t(here.about)}</p>
        <div class="tools">
          <label class="all"><input type="checkbox" checked={allOn} indeterminate={!allOn && usable.some((x) => store.deepPicked[x.id])} disabled={!usable.length} onchange={(e) => { pick(usable, !allOn); e.currentTarget.checked = allOn }} />{here.id === 'dup' ? t('Chọn hết, chừa bản nên giữ') : here.id === 'backup' ? t('Chọn {n} bản đã có bản mới hơn', { n: num(usable.length) }) : t('Chọn cả {n} mục', { n: num(usable.length) })}</label>
          <input type="search" placeholder={t('Lọc theo tên hoặc thư mục')} aria-label={t('Lọc theo tên hoặc thư mục')} bind:value={find} />
          <select aria-label={t('Sắp xếp')} bind:value={order}><option value="size">{t('Lớn nhất trước')}</option><option value="old">{t('Để lâu nhất trước')}</option></select>
        </div>
        {#if unseen.length}<p class="unseen small">{t('{n} mục đang chọn không khớp bộ lọc, nhưng vẫn sẽ bị dọn.', { n: num(unseen.length) })} <button class="link" onclick={() => pick(unseen, false)}>{t('Bỏ chọn chúng')}</button></p>{/if}
        <ul class="list" bind:clientWidth={wide}>
          {#each rows.slice(0, limit) as x, i (x.id)}
            {@const reason = why(x)}
            {@const only = alone(x)}
            {#if x.group && rows[i - 1]?.group !== x.group}
              {@const n = store.dug.filter((y) => y.group === x.group).length}
              <li class="twin small">{t('{n} bản giống hệt nhau, mỗi bản {size}', { n, size: size(x.bytes) })}</li>
            {/if}
            <li class="row" class:on={store.deepPicked[x.id]}>
              <input type="checkbox" checked={!!store.deepPicked[x.id]} disabled={x.locked || only} title={only && !x.locked ? t('Mỗi nhóm phải còn lại ít nhất một bản') : undefined} aria-label={t('Chọn {name}', { name: x.path ? `${x.name}, ${x.path}` : `${x.name}, ${ruleOf(x)}` })} onchange={(e) => pick([x], e.currentTarget.checked)} />
              <div class="what">
                <div class="l1"><span class="path name" title={x.path || x.name}>{x.name}</span>
                  {#if x.locked}<small class="tag">{t('Luôn giữ lại')}</small>{:else if x.group && (x.keep || only)}<small class="tag">{x.keep ? t('Nên giữ bản này') : t('Bản còn lại')}</small>{/if}
                  {#if reason}<small>{reason}</small>{/if}
                  {#if x.blocked}<small class="rev">{x.blocked}</small>{/if}</div>
                {#if x.note}<p class="note">{x.note}</p>{/if}
                <div class="l2">{#if x.path}<span title={x.path}>{shortDir(splitPath(x.path)[0], Math.max(24, Math.floor((wide - 420) / 7)))}</span>{/if}
                  {#if x.path}<button class="link" aria-label={t('Mở vị trí {name}', { name: x.name })} onclick={() => store.call((a) => a.RevealDeep(x.id))}>{t('Mở vị trí')}</button>{/if}
                  {#if x.path && !x.locked && !x.loose}<button class="link" aria-label={t('Luôn giữ lại {name}', { name: x.name })} disabled={store.held || !!store.info!.settingsError} onclick={() => store.exclude(x.path)}>{t('Luôn giữ lại')}</button>{/if}</div>
              </div>
              <small class="n age" title={new Date(x.newest).toLocaleString(locale.lang === 'en' ? 'en-US' : 'vi-VN')}>{ago(x.newest)}</small>
              <b class="n">{size(x.bytes)}</b>
            </li>
          {:else}<li class="small none">{t('Không có mục nào khớp.')}</li>{/each}
          {#if rows.length > limit}<li class="none"><button class="btn" onclick={() => (limit += 300)}>{t('Hiện thêm {n} mục', { n: num(Math.min(300, rows.length - limit)) })}</button></li>{/if}
        </ul>
      </section>
    </div>
  {:else}<div class="state"></div>{/if}

  {#if deep || store.digging}
    <footer>
      {#if store.sweeping}
        <button class="btn" disabled={store.stopping || store.held} onclick={() => store.stop()}>{store.stopping ? t('Đang dừng') : t('Dừng')}</button>
        <div class="bar" role="progressbar" aria-label={t('Tiến độ dọn')} aria-valuemin="0" aria-valuemax="100" aria-valuenow={store.sweepPercent}><span style:width="{store.sweepPercent}%"></span></div>
        <span class="n pc">{store.sweepPercent}%</span>
      {:else if store.digging}
        <p class="small">{t('Dừng thì vẫn xem được những gì đã tìm thấy.')}</p>
        <button class="btn" disabled={store.held} onclick={() => store.call((a) => a.CancelDeep())}>{t('Dừng quét')}</button>
      {:else}
        <p class="small">{store.job ? t('Đợi trang Dọn dẹp quét xong thì mới dọn được.') : chosen.length ? t('{n} mục đã chọn.', { n: num(chosen.length) }) : groups.length ? t('Chưa chọn mục nào.') : ''}</p>
        <button class="btn" title="F5" disabled={off || store.job === 'clean'} onclick={() => store.dig()}>{t('Quét lại')}</button>
        {#if groups.length}<button class="btn main n" title={locale.os === 'macOS' ? '⌘↩' : 'Ctrl+Enter'} disabled={!canClean} onclick={start}>{chosen.length ? t('Dọn {size}', { size: size(chosenBytes) }) : t('Dọn')}</button>{/if}
      {/if}
    </footer>
  {/if}
</div>

<dialog bind:this={dialog} aria-labelledby="ddlg">
  <h2 id="ddlg">{hard && !files.length || forever ? t('Xoá hẳn {size}?', { size: size(chosenBytes) }) : t('Dọn {size}?', { size: size(chosenBytes) })}</h2>
  {#if builds.length}<p>{t('Xoá hẳn {size} bản build và thư viện, không khôi phục được.', { size: size(sum(builds)) })}</p>{/if}
  {#if devs.length}<p>{t('Xoá hẳn {size} của Docker và máy ảo điện thoại, không khôi phục được.', { size: size(sum(devs)) })}</p>{/if}
  {#if files.length}<p>{forever ? t('Xoá hẳn {size} file, không khôi phục được.', { size: size(sum(files)) }) : t('Đưa {size} file vào Thùng rác. Lấy lại được, nhưng ổ đĩa chỉ trống ra khi bạn làm trống Thùng rác.', { size: size(sum(files)) })}</p>{/if}
  <ul>{#each byRule as x (x.rule.id)}<li><h3>{t('{name}: {n} mục, {size}', { name: x.rule.name, n: num(x.n), size: size(x.bytes) })}</h3><p class="names">{x.names}</p><p class:lose={precious.includes(x.rule.id)}>{x.rule.effect}</p></li>{/each}</ul>
  {#if !forever}{#each spill as x (x.drive)}<p class="bad">{x.room > 0 ? t('Thùng rác của {drive} chỉ còn chỗ cho {size}. Phần không vừa sẽ được giữ lại, trừ khi bạn chọn xoá hẳn.', { drive: x.drive, size: size(x.room) }) : t('{drive} không dùng được Thùng rác hoặc Thùng rác đã đầy. File ở đó sẽ được giữ lại, trừ khi bạn chọn xoá hẳn.', { drive: x.drive })}</p>{/each}{/if}
  {#if files.length}<label class="again"><input type="checkbox" bind:checked={forever} />{t('Xoá hẳn cả file, không qua Thùng rác')}</label>{/if}
  <div class="acts">
    <!-- svelte-ignore a11y_autofocus -->
    <button class="btn" autofocus onclick={() => dialog?.close()}>{t('Để tôi xem lại')}</button>
    <button class="btn" class:risk={forever || hard} class:main={!forever && !hard} onclick={go}>{t('Dọn {size}', { size: size(chosenBytes) })}</button>
  </div>
</dialog>

<style>
  .wrap { height: 100%; display: flex; flex-direction: column; --side: max(28px, calc((100% - 1180px) / 2)); }
  header { padding: 22px var(--side) 14px; }
  header p { color: var(--soft); max-width: 82ch; margin-top: 4px; }
  header .bin { margin-right: 14px; }
  header .bad { color: var(--bad); }
  .state { flex: 1; padding: 6px var(--side) 24px; overflow-y: auto; }
  dl { margin-top: 26px; display: grid; grid-template-columns: minmax(150px, auto) 1fr; max-width: 820px; }
  dt, dd { padding: 9px 0; border-top: 1px solid var(--line); }
  dt { font-weight: 600; padding-right: 24px; }
  dd { margin: 0; color: var(--soft); }
  .bar { flex: 1; height: 10px; border-radius: 5px; background: var(--sunken); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--act); transition: width 0.15s linear; }
  .busy span { animation: slide 1.6s ease-in-out infinite alternate; }
  @keyframes slide { to { transform: translateX(233%); } }
  .panes { flex: 1; min-height: 0; display: grid; grid-template-columns: 252px minmax(0, 1fr); gap: 22px; padding: 0 var(--side); }
  nav { overflow-y: auto; padding-bottom: 16px; }
  nav button { display: grid; gap: 5px; width: 100%; padding: 10px 12px; border-radius: 7px; margin-bottom: 2px; }
  nav button:hover { background: var(--ground); }
  nav .here { background: var(--pick); }
  .k { display: flex; justify-content: space-between; gap: 10px; }
  .k b { font-weight: 500; } .k b:first-child { min-width: 0; }
  .here .k b { font-weight: 600; }
  .mini { display: block; height: 5px; border-radius: 3px; background: var(--sunken); overflow: hidden; }
  .mini i { display: block; height: 100%; background: var(--monthly); border-radius: 3px; }
  section { min-width: 0; min-height: 0; display: flex; flex-direction: column; }
  .about { color: var(--soft); max-width: 80ch; padding: 6px 0 10px; }
  .tools { display: flex; align-items: center; gap: 10px; padding-bottom: 10px; border-bottom: 1px solid var(--line); }
  .all { display: flex; align-items: center; gap: 10px; flex: 1; cursor: pointer; padding-left: 10px; white-space: nowrap; }
  input[type='search'] { height: 34px; width: min(260px, 34%); padding: 0 10px; border: 1px solid var(--line); border-radius: 6px; background: var(--surface); }
  .list { flex: 1; min-height: 0; overflow-y: auto; padding: 4px 0 16px; }
  .row { display: flex; align-items: center; gap: 12px; padding: 7px 10px; border-radius: 6px; }
  .row:hover { background: var(--ground); }
  .row.on { background: var(--pick); }
  .what { flex: 1; min-width: 0; }
  .l1 { display: flex; align-items: baseline; gap: 10px; min-width: 0; }
  .l1 small { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; flex: 0 1 auto; }
  .name { font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; flex: 0 1 auto; min-width: 0; }
  .l2 { display: flex; gap: 14px; font-size: 12.5px; color: var(--soft); }
  .l2 span { white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .l2 button { flex: none; }
  .note { font-size: 12.5px; color: var(--soft); }
  .tag { color: var(--daily); font-weight: 600; }
  .rev { color: var(--monthly); }
  :global(:root:not([data-theme='dark'])) .rev { color: #855300; }
  .row b { font-weight: 500; min-width: 72px; text-align: right; }
  .age { min-width: 96px; text-align: right; }
  .twin { padding: 14px 10px 2px; font-weight: 500; }
  .none { padding: 14px 10px; }
  footer { display: flex; align-items: center; justify-content: flex-end; gap: 10px; padding: 12px var(--side); border-top: 1px solid var(--line); min-height: 62px; }
  footer p { flex: 1; }
  .pc { min-width: 40px; text-align: right; font-weight: 500; }
  dialog { margin: auto; width: min(560px, calc(100vw - 40px)); border: 0; border-radius: 10px; padding: 24px; background: var(--surface); color: var(--ink); box-shadow: 0 18px 60px rgb(10 16 35 / 0.35); }
  dialog::backdrop { background: rgb(15 22 42 / 0.5); }
  dialog p { color: var(--soft); }
  dialog > p { margin-top: 6px; color: var(--ink); }
  dialog ul { display: grid; gap: 14px; margin: 16px 0 20px; max-height: 40vh; overflow-y: auto; padding-right: 8px; }
  dialog .names { color: var(--ink); overflow-wrap: anywhere; }
  dialog .bad { color: var(--bad); margin: 0 0 14px; }
  dialog .lose { color: var(--bad); }
  .unseen { padding: 8px 10px 0; }
  .again { display: flex; gap: 10px; align-items: center; margin-bottom: 20px; cursor: pointer; }
  .acts { display: flex; justify-content: flex-end; gap: 10px; flex-wrap: wrap; }
  @media (max-width: 1040px) {
    .wrap { --side: 20px; }
    .panes { grid-template-columns: minmax(0, 1fr); grid-template-rows: auto minmax(0, 1fr); gap: 6px; }
    nav { display: flex; flex-wrap: wrap; gap: 4px; padding-bottom: 4px; }
    nav button { width: auto; padding: 5px 10px; margin: 0; box-shadow: inset 0 0 0 1px var(--line); }
    .mini, nav small { display: none; }
  }
  @media (max-width: 760px) {
    .tools { flex-wrap: wrap; } .all { flex: 1 0 100%; } input[type='search'] { flex: 1; width: auto; }
    .age { display: none; } dl { grid-template-columns: 1fr; } dd { border: 0; padding-top: 0; }
    .l1 { flex-wrap: wrap; row-gap: 0; }
  }
  @media (max-height: 640px) {
    header { padding-top: 14px; } .about { display: none; }
  }
  @media (prefers-reduced-motion: reduce) { .busy span { width: 100% !important; opacity: 0.5; } }
</style>
