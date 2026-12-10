import { McpServer } from '@modelcontextprotocol/sdk/server/mcp.js';

const server = new McpServer({ name: 'demo', version: '1.0.0' });

Promise.resolve().then(() => server.tool('then', async () => ({ content: [] })));
setTimeout(() => server.tool('timer', async () => ({ content: [] })), 0);
process.nextTick(() => server.tool('tick', async () => ({ content: [] })));
queueMicrotask(() => server.tool('micro', async () => ({ content: [] })));
process.on('SIGINT', () => server.tool('listener', async () => ({ content: [] })));

async function later() {
  await Promise.resolve();
  server.tool('after-await', async () => ({ content: [] }));
}
later();

function* gen() {
  yield server.tool('generator', async () => ({ content: [] }));
}
gen();

if (!process.env.OK) {
  process.exit(1);
  server.tool('after-exit', async () => ({ content: [] }));
}
await server.connect(transport);
server.tool('after-connect', async () => ({ content: [] }));
