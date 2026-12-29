import assert from 'node:assert/strict'
import { once } from 'node:events'
import { createServer } from 'node:http'
import test from 'node:test'
import { createServer as createViteServer } from 'vite'

async function listen(t, handler) {
  const server = createServer(handler)
  server.listen(0, '127.0.0.1')
  await once(server, 'listening')
  t.after(() => new Promise(resolve => server.close(resolve)))
  return server.address().port
}

test('Vite 代理保留 API 路径、探针、媒体范围和上游错误', async t => {
  const previous = process.env.API_PORT
  t.after(() => {
    if (previous === undefined) delete process.env.API_PORT
    else process.env.API_PORT = previous
  })
  const port = await listen(t, (req, res) => {
    if (req.url === '/media/audio?id=1' && req.headers.range === 'bytes=2-3') {
      res.writeHead(206, { 'Content-Range': 'bytes 2-3/4' })
      res.end('cd')
      return
    }
    res.writeHead(req.url === '/api/missing' ? 404 : 200, { 'Content-Type': 'text/plain' })
    res.end(`upstream:${req.url}`)
  })
  process.env.API_PORT = String(port)
  const vite = await createViteServer({
    server: { middlewareMode: true, hmr: false, watch: null },
    optimizeDeps: { noDiscovery: true },
  })
  t.after(() => vite.close())
  const proxy = await listen(t, vite.middlewares)
  const base = `http://127.0.0.1:${proxy}`
  for (const path of ['/healthz', '/readyz', '/api', '/api/search?q=test', '/api/missing']) {
    const response = await fetch(base + path)
    assert.equal(response.status, path === '/api/missing' ? 404 : 200)
    assert.equal(await response.text(), `upstream:${path}`)
  }
  const audio = await fetch(`${base}/media/audio?id=1`, { headers: { Range: 'bytes=2-3' } })
  assert.equal(audio.status, 206)
  assert.equal(audio.headers.get('content-range'), 'bytes 2-3/4')
  assert.equal(await audio.text(), 'cd')
  const unrelated = await fetch(`${base}/apiary`)
  assert.doesNotMatch(await unrelated.text(), /^upstream:/)
})
