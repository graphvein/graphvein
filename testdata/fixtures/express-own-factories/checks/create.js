const express = require('express');
module.exports = function create() { const app = express(); app.get('/tested', (req, res) => res.json({})); return app; };
