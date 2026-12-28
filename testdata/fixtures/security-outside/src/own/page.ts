import axios from "axios";
import { openBase, ownBase, replacedBase } from "./base";

declare const window: { pageData: { baseURL: string } };

const own = axios.create({ baseURL: ownBase });
const open = axios.create({ baseURL: openBase });
const replaced = axios.create({ baseURL: replacedBase });

// These stay on the server that serves the page.
export async function stays(widget: { name: string }) {
  await fetch("img/user-default.png");
  await own.get("/proxy/admins");
  await fetch(proxyUrl(widget), { method: "POST" });
}

function proxyUrl(widget: { name: string }) {
  const params = new URLSearchParams({ name: widget.name });
  return `/api/services/proxy?${params.toString()}`;
}

// Where these go is not known.
export async function unknown(secure: boolean, host: string, widget: { url: string }) {
  await fetch("http" + (secure ? "s" : "") + "://" + host + "/a");
  await open.get("/open/admins");
  await replaced.get("/replaced/admins");
  await fetch(window.pageData.baseURL + "/api/login", { method: "POST" });
  await fetch(widgetUrl(widget));
}

function widgetUrl(widget: { url: string }) {
  return `${widget.url}?format=json`;
}
