import express from "express";

const app = express();
app.get("/admin/report", (req, res) => res.json({}));
app.listen(8080);
