import express from "express";

const app = express();
app.get("/outbox", (req, res) => res.json([]));
app.listen(8025);
