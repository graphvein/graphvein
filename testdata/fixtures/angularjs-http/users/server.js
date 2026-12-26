const express = require('express');
const app = express();

app.get('/api/users/:id', (req, res) => res.json({}));
// The same path as the orders service: only the gateway tells them apart.
app.get('/orders', (req, res) => res.json([]));

app.listen(3000);
