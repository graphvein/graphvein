import express from "express";
const app = express();
const admin = express();
app.use((req, res, next) => (req.headers.authorization ? next() : res.status(401).end()));
admin.delete("/db", (req, res) => res.status(204).end());
app.use(process.env.PREFIX, admin);
app.listen(3000);
