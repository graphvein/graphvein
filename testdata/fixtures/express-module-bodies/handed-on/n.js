module.exports = (m) => { const r = require('express').Router(); r.get('/y', (q, s) => s.send('R2')); m.exports = r; };
