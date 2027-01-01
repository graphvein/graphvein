// The same with the routes of Express: the keys are a method and a path.
import express from "express";

export const ROUTE_ROLES = {
  "GET /reports": "reader",
  "POST /reports": "editor",
  "DELETE /reports/{id}": "admin",
  "GET /health": null,
};
const app = express();
app.get("/reports", (_req, res) => res.json([]));
app.post("/reports", (_req, res) => res.json({}));
app.delete("/reports/:id", (_req, res) => res.json({}));
app.get("/health", (_req, res) => res.json({}));
app.listen(3000);

// Values that need nothing, however they are written, and values that do.
const NOBODY = null;
const ADMIN = "admin";
const Roles = { none: undefined, owner: "owner" };
const roleOf = (name: string) => name;
export const FORMS = {
  "GET /f/list": [] as const,
  "GET /f/null": null as string | null,
  "GET /f/void": void 0,
  "GET /f/text": ("" as string),
  "GET /f/not": !1,
  "GET /f/nobody": NOBODY,
  "GET /f/none": Roles.none,
  "GET /f/number": 0,
  "GET /f/some": ["reader", "writer"],
  "GET /f/admin": ADMIN as string,
  "GET /f/owner": Roles.owner,
  "GET /f/call": roleOf("x"),
  "GET /f/:id": "param",
  "GET /f/gone": "gone",
};
app.get("/f/list", (_req, res) => res.json({}));
app.get("/f/null", (_req, res) => res.json({}));
app.get("/f/void", (_req, res) => res.json({}));
app.get("/f/text", (_req, res) => res.json({}));
app.get("/f/not", (_req, res) => res.json({}));
app.get("/f/nobody", (_req, res) => res.json({}));
app.get("/f/none", (_req, res) => res.json({}));
app.get("/f/number", (_req, res) => res.json({}));
app.get("/f/some", (_req, res) => res.json({}));
app.get("/f/admin", (_req, res) => res.json({}));
app.get("/f/owner", (_req, res) => res.json({}));
app.get("/f/call", (_req, res) => res.json({}));
app.get("/f/:id", (_req, res) => res.json({}));

// A part that is not read may replace what stands before it.
const dynamic = (): Record<string, string> => JSON.parse("{}");
export const SPREAD = { "GET /reports": "reader", "POST /reports": "editor", ...dynamic(), "GET /health": "ops" };
