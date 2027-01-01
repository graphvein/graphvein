const app = require("../kit")();
const at = "/m";
app.get(at, (req, res) => res.json([1]));
app.route("/m2").get((req, res) => res.json([1]));
module.exports = app;
