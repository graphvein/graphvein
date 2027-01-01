const late = function () {
  var express = require('express');
  var r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  module.exports = r;
};
module.exports = (q, s, n) => n();
module.exports.late = late;
