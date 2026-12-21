// A preview server in a doc folder that no Compose file builds: it
// registers a route, so its calls are production calls (row DS-P).
const express = require('express');

const app = express();

async function preview(req, res) {
  const flow = await fetch('/flows/7');
  res.json(await flow.json());
}

app.get('/preview', preview);
