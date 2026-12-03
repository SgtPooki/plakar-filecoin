// Local bridge between the Plakar store plugin (Go) and Filecoin warm storage (synapse-sdk).
import { createServer } from 'node:http'
import { readFileSync, writeFileSync, appendFileSync, existsSync } from 'node:fs'
import { Synapse, calibration } from '@filoz/synapse-sdk'
import { privateKeyToAccount } from 'viem/accounts'

const PORT = Number(process.env.PORT ?? 7878)
const INDEX = process.env.INDEX ?? 'index.json'
const TIMINGS = process.env.TIMINGS ?? 'timings.jsonl'
const MIN = 127 // smallest piece a provider accepts

// ponytail: key -> piece map lives in a local file. Piece metadata is only in chain events,
// so a real store needs an index piece or an event scan before List can work from another machine.
const index = existsSync(INDEX) ? JSON.parse(readFileSync(INDEX, 'utf8')) : {}
const save = () => writeFileSync(INDEX, JSON.stringify(index, null, 1))

const synapse = Synapse.create({ account: privateKeyToAccount(process.env.PRIVATE_KEY), chain: calibration, source: 'plakar-spike' })
let ctx
const context = async () => (ctx ??= await synapse.storage.createContext({ metadata: { source: 'plakar-spike' } }))

const body = async (req) => { const c = []; for await (const b of req) c.push(b); return Buffer.concat(c) }

createServer(async (req, res) => {
  const [, kind, ...rest] = decodeURIComponent(req.url).split('/')
  const key = rest.join('/')
  try {
    if (kind === 'l') {
      const out = Object.entries(index).filter(([k]) => k.startsWith(key + '/')).map(([k, v]) => ({ mac: k.slice(key.length + 1), size: v.size, mtime: v.mtime }))
      return res.end(JSON.stringify(out))
    }
    if (kind !== 'o') { res.statusCode = 404; return res.end() }
    if (req.method === 'PUT') {
      const data = await body(req)
      const padded = data.length < MIN ? Buffer.concat([data, Buffer.alloc(MIN - data.length)]) : data
      const t0 = Date.now(); let stored
      const r = await (await context()).upload(new Uint8Array(padded), { pieceMetadata: { plakar: key }, onStored: () => { stored = Date.now() } })
      const copy = r.copies[0]
      index[key] = { cid: r.pieceCid.toString(), size: data.length, url: copy.retrievalUrl, dataSetId: String(copy.dataSetId), pieceId: String(copy.pieceId), mtime: new Date().toISOString() }
      save()
      const t = { key, size: data.length, storeMs: stored - t0, totalMs: Date.now() - t0 }
      appendFileSync(TIMINGS, JSON.stringify(t) + '\n'); console.error(JSON.stringify(t))
      return res.end(JSON.stringify({ size: data.length }))
    }
    const e = index[key]
    if (!e) { res.statusCode = 404; return res.end() }
    if (req.method === 'DELETE') { delete index[key]; save(); return res.end() } // ponytail: piece stays on chain; call deletePiece when prune matters
    const range = req.headers.range ?? (e.size < MIN ? `bytes=0-${e.size - 1}` : undefined)
    console.error(JSON.stringify({ get: key, range }))
    const up = await fetch(e.url, { headers: range ? { range } : {} })
    res.statusCode = up.status
    if (up.headers.get('content-range')) res.setHeader('content-range', up.headers.get('content-range'))
    const buf = Buffer.from(await up.arrayBuffer())
    return res.end(req.headers.range ? buf : buf.subarray(0, e.size))
  } catch (err) {
    console.error(req.method, req.url, err)
    res.statusCode = 500; res.end(String(err?.message ?? err))
  }
}).listen(PORT, '127.0.0.1', () => console.error(`sidecar on 127.0.0.1:${PORT}`))
