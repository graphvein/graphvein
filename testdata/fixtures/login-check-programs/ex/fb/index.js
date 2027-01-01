const express = require("express"); const app = express(); app.get("/fb", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/fb-m", (q, s) => s.json({})); m.listen(9100);
const functions = require("firebase-functions"); exports.api = functions.https.onRequest(app);
