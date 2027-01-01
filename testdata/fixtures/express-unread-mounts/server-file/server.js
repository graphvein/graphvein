import http from "http";
import { app } from "./app.js";
const server = http.createServer(app);
start(server);
function start(s) {
  s.listen(3000);
}
