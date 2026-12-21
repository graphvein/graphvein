// A production service kept in the docs folder: Compose builds it
// (service docs), so its calls are production calls (row DS-P).
const express = require('express');

const app = express();

async function getDocument(req, res) {
  const flow = await fetch(`http://api:3000/flows/${req.params.id}`);
  res.json({ id: req.params.id, flow: await flow.json() });
}

app.get('/documents/:id', getDocument);

app.listen(3001);
