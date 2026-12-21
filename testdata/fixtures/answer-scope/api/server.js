const express = require('express');

const app = express();

function getFlow(req, res) {
  res.json({ id: req.params.id });
}

function deleteFlow(req, res) {
  res.sendStatus(204);
}

function health(req, res) {
  res.send('ok');
}

app.get('/flows/:id', getFlow);
app.delete('/flows/:id', deleteFlow);
app.get('/health', health);
app.get('/export', health);

app.listen(3000);
