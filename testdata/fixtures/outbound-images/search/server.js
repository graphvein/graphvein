const express = require("express");
const axios = require("axios");

const server = express();
server.use(express.json());

server.post("/events", (req, res) => res.json({ seen: true }));

server.post("/search", async (req, res) => {
  await axios.post(`${process.env.HUB_URL}/events`, { kind: "search.created" });
  res.status(201).json({});
});

server.listen(process.env.PORT || 3000);

async function backfill() {
  const { data } = await axios.get(`${process.env.HUB_URL}/events`);
  return data;
}

module.exports = { backfill };
