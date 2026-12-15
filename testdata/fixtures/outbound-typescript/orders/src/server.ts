import express from 'express';

const app = express();
app.get('/orders', (_req, res) => res.json([]));
app.get('/orders/:id', (_req, res) => res.json({}));
app.get('/health', (_req, res) => res.send('ok'));
app.listen(3000);
