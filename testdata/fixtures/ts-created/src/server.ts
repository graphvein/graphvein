import express from "express";
import { Away, Missing, Plain, Radarr, Sub, Twice } from "./classes";

const app = express();

function plain(): void {
  new Plain();
}
function radarr(): void {
  new Radarr();
}
function sub(): void {
  new Sub();
}
function away(): void {
  new Away();
}
function missing(): void {
  throw new Missing();
}
function twice(): void {
  new Twice();
}

app.get("/plain", plain);
app.get("/radarr", radarr);
app.get("/sub", sub);
app.get("/away", away);
app.get("/missing", missing);
app.get("/twice", twice);
app.listen(3000);
