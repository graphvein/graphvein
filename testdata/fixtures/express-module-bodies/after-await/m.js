(async () => {
  var express = require('express');
  var r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  await null;
  module.exports.r = r;
})();
