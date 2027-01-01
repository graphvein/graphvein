const express = require('../shared/express');

module.exports = function apiRoutes() {
  const router = express.Router('api');
  router.get('/posts/:id', read);
  router.delete('/posts/:id', read);
  return router;
};

function read(req, res) { res.json({}); }
