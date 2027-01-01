(function () {
  var express = require('express');
  var r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  exports.r = r;
}());
(function () {
  var express = require('express');
  var r = express.Router();
  r.get('/y', (q, s) => s.send('R2'));
  exports.two = r;
}());
