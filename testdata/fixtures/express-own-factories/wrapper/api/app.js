const express = require('../shared/express');
const routes = require('./routes');

module.exports = function setupApi() {
  const api = express('api');
  api.use('/v1', routes());
  api.get('/health', health);
  return api;
};

function health(req, res) { res.json({}); }
