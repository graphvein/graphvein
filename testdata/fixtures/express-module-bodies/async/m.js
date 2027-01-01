;(async () => {
  var express = require('express');
  var r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  module.exports = r;
  await null;
  r.get('/late', (q, s) => s.send('R2'));
})();
