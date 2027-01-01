import express from "express";
export const app = express();
app.delete("/db", (req, res) => res.status(204).end());
configure(app);
function configure(target) {
  target.disable("x-powered-by");
}
