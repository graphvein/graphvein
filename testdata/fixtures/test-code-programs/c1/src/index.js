import express from "express";
import { feed } from "#stories/feed.js";
const app = express();
app.use("/feed", feed);
app.listen(3000);
