(function () {
  var module = { exports: {} };
  var express = require('express');
  var r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  module.exports = r;
}());
const { Router } = require('express');
const r = Router();
r.get('/y', (q, s) => s.send('R2'));
module.exports = r;
