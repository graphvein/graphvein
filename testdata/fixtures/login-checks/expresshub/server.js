const axios = require("axios");
const express = require("express");

const app = express();
const USERS = process.env.USERS_URL;

async function byFetch(req, res, next) {
  const answer = await fetch(`${USERS}/verify`, { headers: { authorization: req.headers.authorization } });
  if (!answer.ok) {
    return res.status(401).end();
  }
  next();
}

async function byAxios(req, res, next) {
  try {
    await axios.get(USERS + "/verify", { headers: { authorization: req.headers.authorization } });
    next();
  } catch (err) {
    res.status(401).end();
  }
}

app.get("/unknown/fetch", byFetch, (req, res) => res.json({}));
app.get("/unknown/axios", byAxios, (req, res) => res.json({}));

app.listen(3000);
