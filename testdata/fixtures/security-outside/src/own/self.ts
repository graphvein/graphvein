import axios from "axios";

// The program asks itself: `listen` in src/server.ts takes the same variables.
export async function settings() {
  return axios.get(`http://${process.env.HOST || "localhost"}:${process.env.PORT || 3000}/settings`);
}

// This machine, whatever the port is.
export async function worker() {
  const baseUrl = `http://localhost:${process.env.WORKER_PORT}`;
  return fetch(`${baseUrl}/jobs`, { method: "POST" });
}

// Not known: no program here listens on this host.
export async function metrics() {
  return axios.get(`http://${process.env.METRICS_HOST || "localhost"}:${process.env.METRICS_PORT || 9100}/metrics`);
}

// Not known: the text behind localhost may go on with a name.
export async function suffix() {
  return fetch(`http://localhost${process.env.SUFFIX}/jobs`);
}

// The same address, put together by a function of the program.
export async function shared() {
  return axios.get(`http://${ownAddress()}/settings`);
}

function ownAddress() {
  let host = process.env.HOST || "localhost";
  if (host.includes(":")) {
    host = `[${host}]`;
  }
  const port = Number(process.env.PORT) || 3000;
  return `${host}:${port}`;
}

// Not known: the function may return another host.
export async function other() {
  return axios.get(`http://${otherAddress()}/settings`);
}

function otherAddress() {
  let host = process.env.HOST || "localhost";
  if (process.env.REMOTE) {
    host = process.env.REMOTE;
  }
  return `${host}:${process.env.PORT}`;
}
