(function () {
  var express = require('express'), app = express();
  app.get('/x', (q, s) => s.send('R1'));
  module.exports = app;
}());
