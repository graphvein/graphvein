const express = require("express");
function setup() {
  const app = express();
  app.delete("/db", (req, res) => res.status(204).end());
  return app;
}
module.exports = setup;
