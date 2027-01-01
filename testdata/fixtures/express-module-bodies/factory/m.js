(function () {
  const express = require('express');
  function make() { const r = express.Router(); r.get('/x', (q, s) => s.send('R1')); return r; }
  module.exports = make;
}());
