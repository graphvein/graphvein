import express from "express";
import { users } from "@acme/core/testing/users";
const app = express();
app.use("/v1", users);
app.listen(3000);
