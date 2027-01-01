import express from "express";
const app = express();
app.use("/admin", async (req, res, next) => (await import("./admin.js")).admin(req, res, next));
app.listen(3000);
