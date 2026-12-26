const express = require("express"); const app = express();
app.get("/list", async (req, res) => {
  const r = await fetch((process.env.U || "http://user:8080") + "/users");
  res.json(await r.json());
});
app.listen(8080);
