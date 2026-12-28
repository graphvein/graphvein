import axios from "axios";

export async function status() {
  const first = await fetch("https://status.planted-page.com/api?token=planted-query");
  const second = await axios.get("http://status.planted-page.com/old");
  return [first.status, second.status];
}

export async function sendMail() {
  return axios.post("https://user:planted-password@mail.planted-post.com/send", {});
}

export async function ping(host: string) {
  return fetch(host);
}

// Not outside systems: this machine, a private network and a placeholder.
export async function own() {
  await fetch("http://127.0.0.1:9000/health");
  await fetch("http://10.0.0.7/health");
  await fetch("https://api.example.com/health");
  await fetch("/status");
}
