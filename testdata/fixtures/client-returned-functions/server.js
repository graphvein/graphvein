const express = require('express');
const app = express();
const handle = (req, res) => res.json({});
app.get('/items', handle);
app.post('/items', handle);
app.get('/api/items', handle);
app.post('/api/items', handle);
app.get('/api/items/:id', handle);
app.listen(3000);
