const express = require('express');

const app = express();

app.get('/health', (req, res) => {
  res.json({ ok: true });
});
app.get('/reports', (req, res) => {
  res.json({ ok: true });
});

app.listen(8080);
