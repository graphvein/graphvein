const express = require("express");
const axios = require("axios");

const server = express();
server.use(express.json());

server.post("/events", (req, res) => res.json({ seen: true }));

server.post("/orders", async (req, res) => {
  await axios.post(`${process.env.HUB_URL}/events`, { kind: "orders.created" });
  res.status(201).json({});
});

server.listen(process.env.PORT || 3000);
