// The project's own way to make an app and a router.
const express = require("express");
const errors = require("./errors");

module.exports = (name) => {
  const app = express();
  app.set("name", name);
  return errors(app);
};
module.exports.Router = (name) => errors(express.Router({ name }));
