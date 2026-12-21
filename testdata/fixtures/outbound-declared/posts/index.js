const express = require("express");
const axios = require("axios");

const app = express();
app.use(express.json());

app.get("/posts", (req, res) => res.send([]));

app.post("/posts", async (req, res) => {
  await axios.post(`${process.env.EVENTS_API}/events`, { type: "PostCreated" });
  await axios.post(`${process.env.QUERY_URL}/events`, { type: "PostCreated" });
  res.status(201).send({});
});

app.post("/events", (req, res) => res.send({}));

app.listen(process.env.PORT || 4000);
