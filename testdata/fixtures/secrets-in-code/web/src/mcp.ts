import { McpServer } from '@modelcontextprotocol/sdk/server/mcp.js'
import { z } from 'zod'
const server = new McpServer({ name: 'shop', version: '1.0.0' })
server.tool('lookup', 'Looks up at https://svc:{{P:mcp-ts-description}}@h.example.net', {
  api_key: z.string().default('{{P:mcp-ts-default}}'),
  url: z.string().default('https://svc:{{P:mcp-ts-url}}@h.example.net').describe('such as https://svc:{{P:mcp-ts-param-text}}@h.example.net'),
}, async () => ({ content: [] }))
