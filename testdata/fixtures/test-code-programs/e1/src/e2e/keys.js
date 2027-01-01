const { Router } = require("../http");
const r = Router();
r.get("/keys", (req, res) => res.json([1]));
module.exports = r;
