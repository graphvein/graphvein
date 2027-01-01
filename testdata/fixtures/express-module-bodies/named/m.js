'use strict';
(function main() {
  var express = require('express');
  var r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  module.exports = r;
}());
