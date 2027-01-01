(function () {
  var express = require('express');
  var r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  exports.r = r;
  module.exports.other = r;
}());
