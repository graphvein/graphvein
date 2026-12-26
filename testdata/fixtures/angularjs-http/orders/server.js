const express = require('express');
const app = express();

app.get('/orders', (req, res) => res.json([]));
app.post('/orders', (req, res) => res.json({}));
app.get('/orders/:id', (req, res) => res.json({}));
app.delete('/orders/:id/lines/:line', (req, res) => res.json({}));

app.listen(3000);
