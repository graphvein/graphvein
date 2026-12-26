// Calls to a service whose address graphvein.yaml lists, from server code.
import express from 'express'

const router = express.Router()
router.get('/v1/overview', async (req, res) => {
  await fetch(`${process.env.TOOLS_URL}/v1/tools`)
  await fetch(`${process.env.UNSET_URL || 'http://svc:{{P:tools-default}}@tools:4000/in/{{R:tools-default-path}}'}/v1/tools`)
  await fetch(`${process.env.UNSET_BASE ?? 'http://svc:{{P:tools-base}}@tools:4000'}/v1/tools`)
  await fetch('http://svc:{{P:tools-elsewhere}}@elsewhere:4000/in/{{R:tools-elsewhere-path}}/v1/tools')
  await fetch(`${process.env.ORDERS_SHORT}/v1/orders`)
  res.json([])
})
export default router
