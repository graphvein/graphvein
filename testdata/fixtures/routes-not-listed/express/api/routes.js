const LRU = require("lru-cache");
const axios = require("axios");
const express = require("../shared/express");
const { list, create } = require("./handlers");

const cache = new LRU({ max: 5 });
const http = axios.create({ baseURL: "https://example.com" });

module.exports = function apiRoutes() {
  const router = express.Router("api");
  router.get("/items", list); // UR-3
  router.post("/items", create); // UR-3
  router.get("name"); // a setting: no path and no handler
  cache.get("/items", list); // UR-D: a cache
  http.get("/items", list); // UR-D: a request
  http.post("/items", { name: "x" }); // UR-D: a request
  return router;
};
