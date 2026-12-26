// Row SH-E42: a send of the handler under a test of the request's method,
// address or path parameters.
const express = require('express');
const app = express();
const router = express.Router();
const deny = (req, res) => { if (req.originalUrl.startsWith('/api/chat')) { res.status(400).json({ no: 1 }); return true; } return false; };
const cut = (req, res) => { if (req.body == null && req.originalUrl?.split('?', 1)[0]?.startsWith('/t/chat')) { res.status(400).json({ no: 1 }); return true; } return false; };
const isChat = (req) => req.originalUrl.includes('chat');
const shared = (req, res) => { if (req.params.id) return res.status(201).json({ one: req.params.id }); res.json({ all: 1 }); };
app.get('/t/plain', (req, res) => { if (deny(req, res)) return; res.json({ a: 1 }); });
app.get('/t/cut', (req, res) => { if (cut(req, res)) return; res.json({ a: 1 }); });
app.get('/t/chat', (req, res) => { if (cut(req, res)) return; res.json({ a: 1 }); });
app.get('/t/asked', (req, res) => { if (isChat(req)) return res.status(400).json({ no: 1 }); res.json({ a: 1 }); });
app.get('/t/method', (req, res) => { if (req.method === 'POST') return res.status(201).json({ made: 1 }); res.json({ a: 1 }); });
app.post('/t/methodnot', (req, res) => { if (req.method !== 'POST') return res.status(405).json({ no: 1 }); res.json({ a: 1 }); });
app.post('/t/methodis', (req, res) => { if (req.method === 'POST') return res.status(201).json({ made: 1 }); res.json({ a: 1 }); });
app.all('/t/any', (req, res) => { if (req.method === 'POST') return res.status(201).json({ made: 1 }); res.json({ a: 1 }); });
app.get('/t/list', (req, res) => { if (['POST', 'PUT'].includes(req.method)) return res.status(201).json({ made: 1 }); res.json({ a: 1 }); });
app.get('/t/given', (req, res) => { if (allowed(req.method)) return res.status(201).json({ made: 1 }); res.json({ a: 1 }); });
function allowed(m) { return m === 'POST'; }
app.get('/t/nested', (req, res) => { if (req.query.zz) { if (req.method !== 'POST') return res.status(405).json({ no: 1 }); } res.json({ a: 1 }); });
app.get('/t/and', (req, res) => { req.method === 'POST' && res.status(201).json({ made: 1 }); if (!res.headersSent) res.json({ a: 1 }); });
app.get('/t/switch', (req, res) => { switch (req.method) { case 'POST': return res.status(201).json({ made: 1 }); default: return res.json({ a: 1 }); } });
app.get('/t/reads', (req, res) => { res.json({ at: req.originalUrl }); });
app.get('/t/logs', (req, res) => { console.log(req.method); if (req.query.s === 'no') return res.status(400).json({ no: 1 }); res.json({ a: 1 }); });
app.get('/t/mw', (req, res, next) => { if (['POST'].includes(req.method)) return res.status(405).json({ no: 1 }); next(); }, (req, res) => { res.json({ a: 1 }); });
app.get('/t/const', (req, res) => { const chat = req.originalUrl.startsWith('/api'); if (chat) return res.status(400).json({ no: 1 }); res.json({ a: 1 }); });
app.get('/t/or', (req, res) => { if (req.query.s === 'no' || req.path === '/x') return res.status(400).json({ no: 1 }); res.json({ a: 1 }); });
app.get('/t/else', (req, res) => { if (!req.originalUrl.startsWith('/api')) { res.json({ a: 1 }); } else { res.status(400).json({ no: 1 }); } });
app.get('/t/try', (req, res) => { try { if (req.method !== 'POST') throw new Error('m'); } catch (e) { return res.status(405).json({ no: 1 }); } res.json({ a: 1 }); });
app.get('/t/items', shared);
app.get('/t/items/:id', shared);
app.get('/t/need/:id', (req, res) => { if (!req.params.id) return res.status(400).json({ no: 1 }); res.json({ a: 1 }); });
app.get('/t/kind/:kind', (req, res) => { if (req.params.kind === '2') return res.status(201).json({ one: 1 }); res.status(404).json({ no: 1 }); });
app.get('/t/row/:id', async (req, res) => { const row = await find(req.params.id, req.query.s); if (!row) return res.status(404).json({ no: 1 }); res.json({ a: 1 }); });
async function find(id, s) { return s === 'no' ? null : { id }; }
app.get('/t/prefix/:id', (req, res) => { if (req.originalUrl.startsWith('/t/prefix/1')) return res.status(201).json({ one: 1 }); res.json({ a: 1 }); });
router.get('/inner', (req, res) => { if (req.url.startsWith('/inner')) return res.status(201).json({ in: 1 }); res.json({ a: 1 }); });
router.get('/other', (req, res) => { if (req.path === '/inner') return res.status(201).json({ in: 1 }); res.json({ a: 1 }); });
app.use('/t/r', router);
module.exports = app;
