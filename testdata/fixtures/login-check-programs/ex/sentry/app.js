const express = require("express"); const app = express(); app.get("/sentry", (q, s) => s.json({}));
const express = require("express"); const m = express(); m.get("/sentry-m", (q, s) => s.json({})); m.listen(9100);
const S = require("@sentry/node"); S.setupExpressErrorHandler(app); module.exports = { app };
