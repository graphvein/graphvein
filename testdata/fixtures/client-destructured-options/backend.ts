import express from 'express';
const app = express();
export function handler() {}
app.get('/t125-do-items', handler);
app.post('/t125-do-items', handler);
app.put('/t125-do-items', handler);
app.patch('/t125-do-items', handler);
app.delete('/t125-do-items', handler);
