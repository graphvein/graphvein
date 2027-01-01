import express from "express";
import { helper, load, log, report } from "./chain-helpers";

const app = express();
const router = express.Router();

// The error handler in front of the route is not run by it.
router
  .use((_err: unknown, _req: express.Request, _res: express.Response, next: express.NextFunction) => {
    log(); // the file
    next();
  })
  .get("/late", (_req, res) => {
    helper(); // GET /late
    res.end();
  });

router
  .route("/c")
  .get((_req, res) => {
    helper(); // GET /c
    res.end();
  })
  .all((_req, res) => {
    report(); // the file
    res.end();
  })
  .put((_req, res) => {
    load(); // PUT /c
    res.end();
  });

// A list of paths has no record: the file.
router.get(["/m1", "/m2"], (_req, res) => {
  helper();
  res.end();
});

app.use(router);
app.listen(3000);
