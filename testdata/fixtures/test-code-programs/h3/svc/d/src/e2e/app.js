const app = require("../kit")();
app.get("/d", (req, res) => res.json([1]));
module.exports = app;
