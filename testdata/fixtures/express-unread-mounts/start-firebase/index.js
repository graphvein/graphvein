const express = require("express");

const metrics = express();
metrics.listen(9100);
const app = express();
app.delete("/db", (req, res) => res.status(204).end());
const functions = require("firebase-functions");
exports.api = functions.region("europe-west1").https.onRequest(app);
