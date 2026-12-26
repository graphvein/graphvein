const express = require('express');

const app = express();

app.get('/health', (req, res) => {
  res.json({ ok: true });
});
app.post('/pay/:id', (req, res) => {
  res.json({ ok: true });
});

app.listen(8080);
