import express from "express";
import { users } from "@t212p/users";
const app = express();
app.get("/t212p/health", (req, res) => res.send("ok"));
app.use("/t212p/users", users);
app.listen(3000);
