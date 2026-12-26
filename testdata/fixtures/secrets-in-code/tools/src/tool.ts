import express from 'express'

const app = express()
app.get('/v1/tools', (req, res) => res.json([]))
app.listen(process.env.PORT || 4000)

export async function run() {
  await fetch(process.env.SHOP_API + '/orders')
  await fetch(`${process.env.CATALOG_API}/orders`)
  await fetch(`${process.env.CATALOG_HOOK}/ping`)
  await fetch(`${process.env.HOOK_URL}/ping`)
  await fetch(`http://${process.env.CATALOG_HOST}/orders`)
  await fetch(`http://${process.env.SHOP_HOST}:8000/orders`)
  await fetch(`${process.env.QUOTED_API}/orders`)
  await fetch(`${process.env.MIXED_API}/orders`)
  await fetch(process.env.LOCAL_API + '/orders')
  await fetch(`${process.env.LOCAL_HOOK}/ping`)
  await fetch(`http://${process.env.LOCAL_HOST}/orders`)
  await fetch((process.env.CATALOG_API || 'http://svc:{{P:tool-default}}@orders:8000') + '/orders')
  await fetch('http://svc:{{P:tool-address}}@tools:4000/v1/tools?token={{P:tool-address-query}}')
}
