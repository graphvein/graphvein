(function (exports, require) {
  var express = require('express');
  var r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  exports.r = r;
})(exports, require);
