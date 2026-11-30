import express from 'express';
const app = express();
export function handler() {}
app.get('/t087/items', handler);
app.get('/t087/users', handler);
app.post('/t087/build/:id/flow', handler);
app.get('/t087/flows', handler);
app.get('/t087/projects/:id', handler);
app.get('/t087/memories', handler);
app.get('/t087/memories/:id/messages', handler);
app.get('/backend/t087/memories', handler);
app.post('/t087/hide', handler);
app.get('/t087/events/:id', handler);
app.get('/t087/items/x', handler);
