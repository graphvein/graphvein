const app = require("../kit")();
app.get("/b", (req, res) => res.json([1]));
module.exports = app;
