import express from "express";
import { save } from "~/testing/store";
import { items } from "~/testing/items";
const app = express();
app.get("/a", save);
app.use("/items", items);
app.listen(3000);
