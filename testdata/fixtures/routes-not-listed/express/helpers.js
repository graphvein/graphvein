// UR-5: a function that registers the path it is given.
const express = require("express");

const app = express();

function page(path, handler) {
  app.get(path, handler);
}

module.exports = { app, page };
