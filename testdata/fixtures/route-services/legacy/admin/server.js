const express = require('express');

const app = express();

app.get('/health', (req, res) => {
  res.json({ ok: true });
});
app.get('/admin', (req, res) => {
  res.json({ ok: true });
});

app.listen(8080);
