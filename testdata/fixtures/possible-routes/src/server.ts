import express from "express";
import { mounted } from "./settings";

const app = express();
const api = express.Router();
api.get("/projects", (req, res) => res.json([]));
api.get("/teams", (req, res) => res.json([]));
app.use(mounted(), api);

app.get("/session", (req, res) => res.json({}));
app.get("/reports/daily", (req, res) => res.json({}));
app.listen(3000);
