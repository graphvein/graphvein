import cookieParser from 'cookie-parser'
import express from 'express'
import basicAuth from 'express-basic-auth'
import { apiKeyAuth, auth, requireApiKey, requireAuth, requireToken, verifyToken } from './middleware'

const guarded = express()
const h = (req, res) => res.json([])
guarded.get('/g/a', basicAuth({ users: { svc: '{{P:guard-users}}' }, realm: 'shop' }), h)
guarded.get('/g/b', basicAuth('admin', '{{P:guard-pair}}'), h)
guarded.get('/g/c', basicAuth('svc:{{P:guard-colon-basic}}'), h)
guarded.get('/g/d', requireAuth('svc:{{P:guard-colon}}'), h)
guarded.get('/g/e', requireToken('supersecret{{P:guard-secret-word}}'), h)
guarded.get('/g/f', requireApiKey('password1{{P:guard-password-word}}'), h)
guarded.get('/g/g', requireToken('{{P:guard-dot}}.{{P:guard-dot-after}}'), h)
guarded.get('/g/i', requireToken(['{{P:guard-list}}', '{{P:guard-list-second}}']), h)
guarded.get('/g/j', apiKeyAuth({ keys: ['{{P:guard-keys}}'] }), h)
guarded.get('/g/k', cookieParser('{{P:guard-cookie}}'), h)
guarded.get('/g/l', auth.basic({ svc: '{{P:guard-auth-basic}}' }), h)
guarded.get('/g/m', verifyToken((t: string) => t === '{{P:guard-function}}'), h)
guarded.use(basicAuth({ users: { svc: '{{P:guard-use}}' } }))

export async function escaped() {
  await fetch('https://h.example.net/a?token=' + hash('{{P:escape-hash}}'))
  await fetch('https://h.example.net/b?token=' + escapeQuery('{{P:escape-query}}'))
  await fetch('https://h.example.net/c?token=' + encodeParam('{{P:escape-param}}'))
  await fetch(`https://h.example.net/d?token=${hashPassword('{{P:escape-password}}')}`)
  await fetch('https://h.example.net/e?token=' + escape('mysecret{{P:escape-secret-word}}'))
  await fetch('https://h.example.net/f?secret_id={{P:query-secret-id}}')
  await fetch('https://h.example.net/g?user[pin]={{P:query-bracket-pin}}&user[auth]={{P:query-bracket-auth}}')
  await fetch('https://h.example.net/i?state=-{{R:query-dash}}')
}
