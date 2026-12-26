const express = require('express');
const app = express();
const answer = (req, res) => res.json({ path: req.path });
app.get('/api/items', answer);
app.get('/api/items/:id', answer);
app.post('/api/items', answer);
app.delete('/api/items/:id', answer);
app.get('/v2/items', answer);
app.listen(3000);
