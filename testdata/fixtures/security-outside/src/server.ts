import express from "express";
import { ping, sendMail, status } from "./calls";

const app = express();

app.get("/status", async (_req, res) => {
  res.json(await status());
});

app.post("/mail", async (_req, res) => {
  res.json(await sendMail());
});

app.get("/ping/:host", async (req, res) => {
  res.json(await ping(req.params.host));
});

// This router is mounted in a way that is not read.
const router = express.Router();
router.post("/logout", (_req, res) => {
  res.end();
});
for (const mount of [{ path: "/auth", router }]) {
  app.use(mount.path, mount.router);
}

const port = Number(process.env.PORT) || 3000;
const host = process.env.HOST;
app.listen(port, host!);
