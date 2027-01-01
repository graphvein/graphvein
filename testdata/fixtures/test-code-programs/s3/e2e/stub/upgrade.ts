import express from "express";
import { port } from "./port";
const app = express();
app.get("/fake", (req, res) => { res.json([]); });
app.listen(port);
