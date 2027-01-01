(function () {
  var express = require('express');
  var r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  const none = express.Router();
  module.exports = none;
  if (process.env.NEVER_SET) { module.exports = r; }
}());
