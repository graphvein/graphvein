import express from "express";

const stub = express();
stub.get("/partners", (req, res) => res.json([]));
