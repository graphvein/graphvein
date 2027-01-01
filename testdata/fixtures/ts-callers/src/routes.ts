import express, { Router } from "express";
import { helper, mark, wrap } from "./helpers";
import { Mailer } from "./models";

export const router = Router();

// CW-2: GET /a -> helper, Mailer; the constant is not the caller.
router.get("/a", (_req, res) => {
  helper();
  new Mailer("a");
  res.json([1].map(() => helper()));
});

// CW-2 through a wrapper: GET /b -> helper; the wrapper itself runs once,
// when the file is loaded: the file -> wrap.
router.get("/b", wrap((_req: unknown, res: express.Response) => {
  helper();
  res.end();
}));

// Each handler of a chain belongs to its own route.
router
  .route("/c")
  .get((_req, res) => {
    helper();
    res.end();
  })
  .post((_req, res) => {
    mark("post");
    res.end();
  });

// The call runs at registration, not in a handler: the file -> mark.
router.use(mark("use") as express.RequestHandler);

// A named function that registers a route stays a caller, beside the route.
export function register(): void {
  router.get("/d", (_req, res) => {
    helper();
    res.end();
  });
}

// A named handler has a record of its own.
router.get("/e", function named(_req, res) {
  helper();
  res.end();
});

// No route is read for a path that is not in the code: the file -> helper.
router.get(process.env.PATH_NAME as string, (_req, res) => {
  helper();
  res.end();
});

const app = express();
app.use("/api", router);
register();
app.listen(3000);
