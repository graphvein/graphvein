const express = require("express"); const app = express(); const adm = express.Router(); adm.get("/wloop", (q, s) => s.json({}));
const table = { "/admin": adm }; Object.entries(table).forEach(([p, r]) => app.use(p, r)); app.listen(1);
