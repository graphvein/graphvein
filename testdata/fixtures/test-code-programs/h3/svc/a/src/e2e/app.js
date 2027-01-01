const app = require("../kit")();
app.get("/a", (req, res) => res.json([1]));
module.exports = app;
