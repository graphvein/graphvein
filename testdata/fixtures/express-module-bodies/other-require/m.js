(function (require) {
  const r = require('./n');
  module.exports = r;
})(() => require('express').Router().get('/y', (q, s) => s.send('R2')));
