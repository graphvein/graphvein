const app = require("../kit")();
app.get("/c", (req, res) => res.json([1]));
module.exports = app;
