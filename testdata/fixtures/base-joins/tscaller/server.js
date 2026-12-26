import axios from "axios";
import express from "express";
import got from "got";
import ky from "ky";

const app = express();
const billing = process.env.BILLING_URL;
const instance = axios.create({ baseURL: process.env.API_URL });
const prefixed = got.extend({ prefixUrl: process.env.API_URL });
const kyPrefixed = ky.create({ prefix: process.env.API_URL });
const kyBased = ky.create({ baseUrl: process.env.API_URL });

app.post("/calls", async (req, res) => {
  await fetch(`${process.env.BILLING_URL}/charge`, { method: "POST" });
  await fetch(billing + "/charge", { method: "POST" });
  await axios.post(`${process.env.API_URL}/refund`);
  await fetch(`${process.env.PLAIN_URL}/charge`, { method: "POST" });
  await fetch((process.env.LOCAL_URL || "http://billing:8080/") + "/charge", { method: "POST" });
  await instance.post("/refund");
  await prefixed.post("refund");
  await kyPrefixed.post("refund");
  await kyBased.post("/charge");
  res.json({});
});
app.listen(3000);
