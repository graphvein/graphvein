import express from 'express';
const app = express();
export function handler() {}
app.get('/api/admin/status', handler);
app.post('/api/admin/config', handler);
app.get('/api/items', handler);
app.get('/local/items', handler);
app.get('/items', handler);
app.get('/other/items', handler);
