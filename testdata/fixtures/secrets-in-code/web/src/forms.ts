import express from 'express'
declare function buildUrl(path: string, query: object): string

export async function names(id: string) {
  await fetch('/api/items?accesstoken={{P:name-accesstoken}}')
  await fetch('/api/items?clientsecret={{P:name-clientsecret}}&auth={{P:name-auth}}&jwt={{P:name-jwt}}')
  await fetch('/api/items?sessionid={{P:name-sessionid}}&sid={{P:name-sid}}&passcode={{P:name-passcode}}')
  await fetch('/api/items?subscription-key={{P:name-subscription-key}}&appKey={{P:name-appkey}}&licensekey={{P:name-licensekey}}')
  await fetch('/api/items?auth[token]={{P:name-bracket}}&q%5Btoken%5D={{P:name-encoded-bracket}}&hmac={{P:name-hmac}}')
  await fetch('https://b.s3.example.net/f?X-Amz-Credential={{P:name-amz-credential}}&X-Amz-Signature={{H:name-amz-signature}}')
  await fetch('https://x.example.net/api;token={{P:matrix-parameter}}/items')
  await fetch('/api/hooks/{{H:path-hex64}}/run')
  await fetch('https://hooks.slack.com/services/T0AB12CD3/B0AB12CD3/{{P:slack-letters}}')
  await fetch('/api/items?token_type=bearer&csrf_token_name=foo&password_reset=pending')
}

export async function expressions(id: string) {
  await fetch(`https://svc:${'{{P:hole-literal}}'}@h.example.net/a`)
  await fetch('https:\/\/svc:{{P:escaped-slashes}}@h.example.net/b')
  await fetch('https://svc:a\x41{{P:escaped-character}}@h.example.net/c')
  await fetch(['https://svc:', '{{P:joined-list}}', '@h.example.net/d'].join(''))
  await fetch('https://svc:'.concat('{{P:concat-user}}', '@h.example.net/e'))
  await fetch('https://h.example.net/f?token='.concat('{{P:concat-parameter}}'))
  await fetch('https://h.example.net/g?' + 'token' + '=' + '{{P:split-name}}')
  await fetch('https://h.example.net/h?' + new URLSearchParams({ token: '{{P:search-params}}' }))
  await fetch(`https://h.example.net/i?${new URLSearchParams({ token: '{{P:search-params-hole}}' })}`)
  await fetch('https://h.example.net/j?token=' + encodeURIComponent('{{P:encoded-call}}'))
  await fetch('https://h.example.net/k?token=' + ('{{P:parenthesis}}'))
  await fetch('https://h.example.net/l?token=' + (process.env.TOK || '{{P:default-operand}}'))
  await fetch(`https://h.example.net/m?token=${process.env.TOK || '{{P:default-in-hole}}'}`)
  await fetch(`https://h.example.net/n?token=${id ? '{{P:conditional-in-hole}}' : ''}`)
  await fetch(buildUrl('/o', { token: '{{P:object-argument}}' }))
}

export const PEM = `-----BEGIN PRIVATE KEY-----
MIIEvQ{{R:pem-first}}
{{R:pem-second}}
-----END PRIVATE KEY-----`
export const settings = `
  host: db
  password: {{P:multi-line-value}}
  url: https://svc:{{P:multi-line-url}}@h.example.net
`
// password: {{P:comment-value}}
export const json = "{\"password\":\"{{P:escaped-json}}\"}"

const app = express()
app.use('/admin', basicAuth({ users: { admin: '{{P:middleware-mount}}' } }))
app.get('/forms', requireToken({ token: '{{P:middleware-object}}' }), (req, res) => res.json({}))
function basicAuth(options: any) { return (req: any, res: any, next: any) => next() }
function requireToken(options: any) { return (req: any, res: any, next: any) => next() }
