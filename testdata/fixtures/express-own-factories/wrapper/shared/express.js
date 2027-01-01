const express = require('express');

// The project's own express(): an app with settings, and a router beside it.
module.exports = (name) => {
  const app = express();
  app.set('name', name);
  app.use(log);
  app.lazyUse = function lazyUse(path, load) {
    app.use(path, (req, res, next) => load()(req, res, next));
  };
  return app;
};

module.exports.Router = (name, options) => {
  const router = express.Router(options);
  router.use(log);
  return router;
};

module.exports._express = express;

function log(req, res, next) { next(); }
