const express = require("express"); const app = express(); app.get("/fb2", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/fb2-m", (q, s) => s.json({})); m.listen(9100);
const { onRequest } = require("firebase-functions/v2/https"); exports.api = onRequest({ cors: true }, app);
