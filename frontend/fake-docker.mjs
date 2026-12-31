// Docker giả cho e2e và cho người muốn thử bằng tay: node fake-docker.mjs in ra địa chỉ để đặt vào CLEANALL_FAKE_DOCKER.
import { createServer } from 'node:http'
import { pathToFileURL } from 'node:url'

export async function docker() {
  const MB = 1024 ** 2, days = (n) => new Date(Date.now() - n * 864e5).toISOString(), id = (c) => c.repeat(64), sha = (c) => 'sha256:' + id(c)
  let cons = [{ Id: id('a'), ImageID: sha('1'), Names: ['/shop-db-1'], Labels: { 'com.docker.compose.project': 'shop' }, vol: 'shop_data', at: days(40) }, { Id: id('b'), ImageID: sha('2'), Names: ['/vua-dung'], Labels: {}, vol: 'moi', at: days(2) }]
  let imgs = [[sha('1'), 'postgres:16', 420], [sha('2'), 'redis:7', 110], [sha('3'), 'node:22', 980], [sha('4'), '', 640]].map(([Id, tag, mb]) => ({ Id, RepoTags: tag ? [tag] : [], Size: mb * MB, SharedSize: 0, Created: Date.parse(days(90)) / 1000 }))
  let vols = [['shop_data', 300], ['moi', 50], ['mo-coi', 75]].map(([Name, mb]) => ({ Name, Driver: 'local', CreatedAt: days(90), Options: null, mb }))
  const calls = []
  const s = createServer((q, r) => {
    const u = new URL(q.url, 'http://docker'), path = u.pathname.replace('/v1.44', ''), [, kind, key] = path.split('/')
    const send = (code, v) => { r.writeHead(code, { 'Content-Type': 'application/json' }); r.end(code === 204 ? undefined : JSON.stringify(v)) }
    if (q.method !== 'GET') calls.push(q.method + ' ' + path + u.search)
    if (path === '/info') return send(200, { ID: 'gia' })
    if (path === '/system/df') return send(200, { Containers: cons.map((c) => ({ ...c, SizeRw: 2 * MB, State: 'exited', Created: 1, Mounts: [{ Type: 'volume', Name: c.vol }] })), Images: imgs, Volumes: vols.map((v) => ({ ...v, UsageData: { Size: v.mb * MB, RefCount: cons.filter((c) => c.vol === v.Name).length } })), BuildCache: [{ Size: 700 * MB, CreatedAt: days(60), LastUsedAt: days(30), InUse: false, Shared: false }] })
    if (path === '/containers/json') { const f = JSON.parse(u.searchParams.get('filters')); return send(200, cons.filter((c) => c.ImageID === f.ancestor?.[0] || c.vol === f.volume?.[0])) }
    if (path === '/images/json') return send(200, imgs)
    if (path.endsWith('/history')) return send(200, [{ Comment: 'buildkit.dockerfile.v0' }])
    if (path === '/build/prune') return send(200, { SpaceReclaimed: 700 * MB })
    const con = cons.find((c) => c.Id === key), img = imgs.find((i) => i.Id === key || i.RepoTags.includes(decodeURIComponent(key))), vol = vols.find((v) => v.Name === key)
    const it = { containers: con, images: img, volumes: vol }[kind]
    if (!it) return send(404, { message: 'not found' })
    if (q.method === 'GET') return send(200, con ? { Created: con.at, State: { Running: false, StartedAt: con.at, FinishedAt: con.at } } : img ? { RepoTags: img.RepoTags, Created: days(90), Metadata: { LastTagTime: '0001-01-01T00:00:00Z' } } : vol)
    cons = cons.filter((c) => c !== it); imgs = imgs.filter((i) => i !== it); vols = vols.filter((v) => v !== it)
    send(204)
  })
  await new Promise((r) => s.listen(0, '127.0.0.1', r))
  return { at: '127.0.0.1:' + s.address().port, calls, close: () => s.close() }
}

if (import.meta.url === pathToFileURL(process.argv[1]).href) console.log('CLEANALL_FAKE_DOCKER=' + (await docker()).at)
