import { readFileSync } from 'node:fs'
import { request } from 'node:http'
import { createServer } from 'node:https'

// Disposable TLS termination for the passive security test.
const [backend, cert, key] = process.argv.slice(2)
const { port } = new URL(backend)
const ingress = createServer({
  cert: readFileSync(cert),
  key: readFileSync(key),
  minVersion: 'TLSv1.2',
}, (incoming, outgoing) => {
  const upstream = request({
    hostname: '127.0.0.1',
    port,
    method: incoming.method,
    path: incoming.url,
    headers: { ...incoming.headers, 'x-forwarded-proto': 'https' },
  }, response => {
    outgoing.writeHead(response.statusCode, response.headers)
    response.pipe(outgoing)
  })
  upstream.on('error', () => {
    if (!outgoing.headersSent) outgoing.writeHead(502)
    outgoing.end()
  })
  outgoing.on('close', () => upstream.destroy())
  incoming.pipe(upstream)
})
ingress.listen(18100, '127.0.0.1')
