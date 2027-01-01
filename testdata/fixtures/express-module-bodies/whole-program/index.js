(function () {
  const express = require('express');
  const BASE = '/base';
  const app = express();
  const r = express.Router();
  r.get('/x', (q, s) => s.send('R1'));
  app.use(BASE, r);
  app.listen(0);
}());
