const express = require("express");
const axios = require("axios");

const server = express();
server.use(express.json());
const seen = [];

server.post("/events", async (req, res) => {
  seen.push(req.body);
  await axios.post(`${process.env.ORDERS_URL}/events`, req.body);
  await axios.post(`${process.env.REVIEWS_URL}/events`, req.body);
  await axios.post(`${process.env.SEARCH_URL}/events`, req.body);
  res.json({});
});

server.get("/events", (req, res) => res.json(seen));

server.listen(process.env.PORT || 3000);
