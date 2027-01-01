(function () {
  var express = require('express');
  var r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  const other = express.Router();
  other.get('/y', (q, s) => s.send('R2'));
  exports.r = other;
  if (!process.env.NEVER_SET) return;
  exports.r = r;
}());
