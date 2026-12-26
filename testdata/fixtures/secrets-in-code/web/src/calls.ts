import axios from 'axios'

const ACCESS_TOKEN = '{{P:ts-const-token}}'
const plain = '{{R:ts-const-plain}}'
const BASE = 'https://svc:{{P:ts-const-base}}@api.example.net'
const table = { prod: 'https://svc:{{P:ts-table-prod}}@api.example.net', dev: 'http://localhost:8000' }
const config = { apiKey: '{{P:ts-object-key}}', url: 'https://api.example.net/v1?api_key={{P:ts-object-url}}' }

export async function direct() {
  await fetch('https://svc:{{P:ts-fetch-user}}@api.example.net/api/items?page=1&token={{P:ts-fetch-query}}')
  await fetch('https://svc:{{P:ts-fetch-twin}}@api.example.net/api/items?page=1&token={{P:ts-fetch-twin-query}}')
  await fetch('/api/items?page=2&lang=en')
  await fetch('/api/items?page=2&token={{P:ts-relative-query}}')
  await fetch('/api/hooks/{{R:ts-path-token}}/run')
  await fetch('/api/hooks/{{R:ts-path-token-twin}}/run')
  await fetch('/hooks/{{K:express-path}}', { method: 'POST' })
  await fetch('/api/items#access_token={{P:ts-fragment}}')
  await fetch('/api/items?q={{R:ts-query-entropy}}')
}

export async function composed(kind: 'prod' | 'dev', flag: boolean) {
  await fetch(`${BASE}/api/composed`)
  await fetch(`/api/items?access_token=${ACCESS_TOKEN}`)
  await fetch(`/api/items?q=${plain}&page=3`)
  await fetch(`/api/hooks/${plain}/run`)
  await fetch(table[kind] + '/api/table')
  await fetch('https://svc:' + '{{P:ts-concat-split}}' + '@api.example.net/api/split')
  await fetch(flag ? 'https://svc:{{P:ts-conditional}}@api.example.net/api/a' : '/api/b')
  await fetch(new URL('/api/url?token={{P:ts-new-url}}', 'https://svc:{{P:ts-new-url-base}}@api.example.net'))
  await fetch(config.url + '&key=' + config.apiKey)
  await fetch((process.env.API_BASE || 'https://svc:{{P:ts-env-default}}@api.example.net') + '/api/env')
  await fetch(`${import.meta.env.VITE_API ?? 'https://svc:{{P:ts-vite-default}}@api.example.net'}/api/vite`)
}

const client = axios.create({
  baseURL: 'https://svc:{{P:axios-base}}@api.example.net/v2',
  params: { token: '{{P:axios-params}}' },
  auth: { username: 'svc', password: '{{P:axios-auth}}' },
  headers: { Authorization: 'Bearer {{R:axios-header}}', 'X-Api-Key': '{{P:axios-header-key}}' },
})

export const items = () => client.get('/items?signature={{P:axios-query}}')
export const other = () => axios({ url: 'https://svc:{{P:axios-config-url}}@api.example.net/api/other', method: 'post', auth: { username: 'u', password: '{{P:axios-config-auth}}' } })

export async function request(path: string, token = '{{P:ts-param-default}}') {
  return fetch(`https://svc:{{P:ts-wrapper}}@api.example.net${path}?token=${token}`, { headers: { Authorization: 'Bearer {{R:ts-fetch-header}}' } })
}
export const wrapped = () => request('/api/wrapped?secret={{P:ts-wrapper-arg}}')
