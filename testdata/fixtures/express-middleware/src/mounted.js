const express = require('express');

const mounted = express.Router();
mounted.get('/here', (req, res) => {
  res.json({ here: true });
});

module.exports = { mounted };
