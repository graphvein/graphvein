import express from 'express';
const app = express();
export function handler() {}
app.get('/t081-items', handler);
app.post('/t081-items', handler);
app.put('/t081-items', handler);
app.patch('/t081-items', handler);
app.delete('/t081-items', handler);
app.all('/t081-any', handler);
app.get('/t081-env', handler);
app.get('/t081-url/a', handler);
app.get('/t081-url/b', handler);
