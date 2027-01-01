const express = require('express');
const r = express.Router();
r.get('/x', (q, s) => s.send('R1'));
exports.r = r;
(function (exports) {
  const r = express.Router();
  r.get('/y', (q, s) => s.send('R2'));
  exports.r = r;
})({});
