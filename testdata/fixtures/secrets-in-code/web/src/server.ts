import express from 'express'
import got from 'got'
import http from 'node:http'
import nodeFetch from 'node-fetch'
import { request } from 'undici'
import { Pool } from 'pg'
import { DataSource } from 'typeorm'
import { Sequelize } from 'sequelize'

const app = express()
const HOOK = '/hooks/{{K:express-const-path}}'
app.post('/hooks/{{K:express-path}}', async (req, res) => {
  await got('https://svc:{{P:got-user}}@api.example.net/api/got?token={{P:got-query}}')
  await nodeFetch('https://svc:{{P:node-fetch-user}}@api.example.net/api/nf?token={{P:node-fetch-query}}')
  await request('https://svc:{{P:undici-user}}@api.example.net/api/undici?token={{P:undici-query}}')
  http.request({ hostname: 'api.example.net', path: '/api/http?token={{P:http-query}}', auth: 'svc:{{P:http-auth}}' })
  http.get('http://svc:{{P:http-user}}@api.example.net/api/http')
  if (req.query.key === '{{P:express-compare}}') return res.status(401).json({ error: 'https://svc:{{P:express-body}}@h.example.net' })
  res.json({ ok: true })
})
app.get(HOOK, (req, res) => res.json({}))
app.get('/api/items', (req, res) => res.json([]))
app.get('/api/hooks/:id/run', (req, res) => res.json({}))
app.get('/ok/:id', (req, res) => { const { token = '{{P:express-query-default}}' } = req.query; res.redirect('https://svc:{{P:express-redirect}}@h.example.net/?token=' + token) })
export const pool = new Pool({ connectionString: 'postgres://svc:{{P:pg-pool}}@db:5432/app', password: '{{P:pg-password}}' })
export const source = new DataSource({ type: 'postgres', url: 'postgres://svc:{{P:typeorm-url}}@db/app', password: '{{P:typeorm-password}}', entities: [] })
export const sequelize = new Sequelize('postgres://svc:{{P:sequelize-url}}@db:5432/app')
export const sequelize2 = new Sequelize('app', 'svc', '{{P:sequelize-argument}}', { dialect: 'postgres' })
app.listen(3000)
