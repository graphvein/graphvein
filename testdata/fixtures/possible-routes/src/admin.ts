import express from "express";

const admin = express();
admin.get("/session", (req, res) => res.json({}));
admin.listen(3001);
