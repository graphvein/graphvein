import { make } from "../http.js";
export const feed = make();
feed.get("/x", (req, res) => res.json([1]));
