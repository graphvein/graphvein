const express = require("express");

const app = express();

app.get("/health", (req, res) => res.send("ok"));
app.get("/uniqueid", (req, res) => res.json({ id: 1 }));
app.get("/history/:id", (req, res) => res.json([]));
app.post("/login", (req, res) => res.json({}));
app.put("/settings", (req, res) => res.json({}));
app.patch("/profile", (req, res) => res.json({}));
app.delete("/sessions/:id", (req, res) => res.json({}));
app.get("/files/:folder/:name", (req, res) => res.send(""));
app.delete("/devices/:id", (req, res) => res.json({}));

app.listen(8081);
