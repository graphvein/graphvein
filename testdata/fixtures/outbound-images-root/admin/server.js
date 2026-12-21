const express = require("express");
const axios = require("axios");

const server = express();
server.use(express.json());

server.post("/replay", async (req, res) => {
  await axios.post("http://orders-svc:3000/replay", req.body);
  await axios.post("http://reviews-svc:3000/replay", req.body);
  await axios.post("http://search-svc:3000/replay", req.body);
  res.json({});
});

server.listen(process.env.PORT || 3000);
