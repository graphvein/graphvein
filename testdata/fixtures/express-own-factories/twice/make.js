const express = require('express');
function make(name) { const app = express(); app.set('name', name); app.get('/both', both); return app; }
function both(req, res) { res.json([]); }
module.exports = make;
