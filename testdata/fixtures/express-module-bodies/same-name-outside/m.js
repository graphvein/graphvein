const express = require('express');
const r = express.Router();
r.get('/y', (q, s) => s.send('R2'));
(function () {
  const r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  module.exports = r;
}());
