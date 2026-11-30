import express from 'express';
const app = express();
export function handler() {}
app.get('/api/eb', handler);
app.post('/api/eb/jobs', handler);
