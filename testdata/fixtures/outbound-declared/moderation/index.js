const express = require("express");
const axios = require("axios");

const app = express();
app.use(express.json());

app.post("/events", async (req, res) => {
  await axios.post(`${process.env.EVENTS_API}/events`, { type: "CommentModerated" });
  await axios.post(`${process.env.AUDIT_API}/events`, { type: "CommentModerated" });
  await axios.post(`${process.env.PAY_API}/v1/charges`, { amount: 1 });
  res.send({});
});

app.listen(process.env.PORT || 4003);
