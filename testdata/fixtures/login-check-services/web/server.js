const axios = require("axios");
const express = require("express");

const app = express();
const KEY = process.env.SERVICE_KEY;
const users = axios.create({ headers: { "X-Service-Key": KEY } });

async function byFetch(req, res, next) {
  const answer = await fetch(`${process.env.USERS_URL}/seen/verify`, { headers: { authorization: req.headers.authorization } });
  if (!answer.ok) {
    return res.status(401).end();
  }
  next();
}

async function byAnyValue(req, res, next) {
  // fetch sends the text "undefined" for a header that is not there.
  const answer = await fetch(`${process.env.USERS_URL}/seen/any-value`, { headers: { authorization: req.headers.authorization } });
  if (!answer.ok) {
    return res.status(401).end();
  }
  next();
}

async function byAxios(req, res, next) {
  try {
    await axios.get(process.env.USERS_URL + "/seen/verify", { headers: { authorization: req.headers.authorization } });
  } catch (err) {
    return res.status(401).end();
  }
  next();
}

async function byResponse(req, res, next) {
  try {
    await axios.get(process.env.USERS_URL + "/seen/verify", { headers: { authorization: req.headers.authorization } });
  } catch (err) {
    if (err.response && err.response.status === 401) {
      return res.status(401).end();
    }
    return res.status(503).end();
  }
  next();
}

// The asked route only looks whether a login is there.
async function byAxiosStatus(req, res, next) {
  try {
    await axios.get(process.env.USERS_URL + "/seen/any-value", { headers: { authorization: req.headers.authorization } });
  } catch (err) {
    if (err.response && err.response.status === 401) {
      return res.status(401).end();
    }
    return res.status(503).end();
  }
  next();
}

async function onlyRefusals(req, res, next) {
  try {
    await axios.get(process.env.USERS_URL + "/seen/verify", { headers: { authorization: req.headers.authorization } });
  } catch (err) {
    if (err.response) {
      return res.status(401).end();
    }
  }
  next();
}

async function anyStatus(req, res, next) {
  const answer = await axios.get(process.env.USERS_URL + "/seen/verify", {
    headers: { authorization: req.headers.authorization },
    validateStatus: () => true,
  });
  if (!answer.data.user) {
    return res.status(401).end();
  }
  next();
}

async function ownInstance(req, res, next) {
  try {
    await users.get(process.env.USERS_URL + "/seen/verify", { headers: { authorization: req.headers.authorization } });
  } catch (err) {
    return res.status(401).end();
  }
  next();
}

async function ownKey(req, res, next) {
  const answer = await fetch(`${process.env.USERS_URL}/seen/verify`, {
    headers: { authorization: req.headers.authorization, "x-service-key": KEY },
  });
  if (!answer.ok) {
    return res.status(401).end();
  }
  next();
}

async function ownFallback(req, res, next) {
  const answer = await fetch(`${process.env.USERS_URL}/seen/verify`, {
    headers: { authorization: req.headers.authorization || KEY, cookie: req.headers.cookie },
  });
  if (!answer.ok) {
    return res.status(401).end();
  }
  next();
}

async function unread(req, res, next) {
  const answer = await fetch(`${process.env.USERS_URL}/seen/verify`, {
    headers: { authorization: req.headers.authorization },
    dispatcher: settings.dispatcher,
  });
  if (!answer.ok) {
    return res.status(401).end();
  }
  next();
}

app.get("/seen/fetch", byFetch, (req, res) => res.json({}));
app.get("/unknown/any-value", byAnyValue, (req, res) => res.json({}));
app.get("/seen/axios-response", byResponse, (req, res) => res.json({}));
app.get("/seen/axios", byAxios, (req, res) => res.json({}));
app.get("/unknown/axios-status", byAxiosStatus, (req, res) => res.json({}));
app.get("/unknown/open", onlyRefusals, (req, res) => res.json({}));
app.get("/unknown/any-status", anyStatus, (req, res) => res.json({}));
app.get("/unknown/own-instance", ownInstance, (req, res) => res.json({}));
app.get("/unknown/own-key", ownKey, (req, res) => res.json({}));
app.get("/unknown/own-fallback", ownFallback, (req, res) => res.json({}));
app.get("/unknown/unread", unread, (req, res) => res.json({}));

app.listen(3000);
