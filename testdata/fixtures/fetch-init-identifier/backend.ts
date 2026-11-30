import express from 'express';
const app = express();
export function handler() {}
app.get('/t085-items', handler);
app.post('/t085-items', handler);
app.put('/t085-items', handler);
app.patch('/t085-items', handler);
app.delete('/t085-items', handler);
