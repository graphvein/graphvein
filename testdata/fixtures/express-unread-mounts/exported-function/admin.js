const express = require("express");
module.exports = function setup() {
  const app = express();
  app.delete("/db", (req, res) => res.status(204).end());
  return app;
};
