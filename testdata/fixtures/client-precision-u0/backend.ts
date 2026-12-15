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
// T121 (row CP-12): literal routes registered before the parameter route,
// in the order a FastAPI router of the same shape uses.
app.get('/t121/files/search', handler);
app.get('/t121/files/user/search', handler);
app.get('/t121/files/count', handler);
app.get('/t121/files/user/count', handler);
app.get('/t121/files/:id', handler);
app.get('/t121/files/:id/meta', handler);
