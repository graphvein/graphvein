const express = require('express');

const app = express();
app.get('/users', (req, res) => res.json([]));
app.get('/users/:id', (req, res) => res.json({}));
app.get('/api/profile', (req, res) => res.json({}));
app.get('/health', (req, res) => res.send('ok'));
app.listen(3000);
