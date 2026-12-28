import fetch from "node-fetch";

// The path keeps `bot`, and the method stands in the code.
export async function notify(token: string, text: string) {
  const config = {
    method: "POST",
    headers: headers(token),
    body: JSON.stringify({ text }),
  };
  return fetch(`https://chat.planted-relay.com/bot${token}/sendMessage`, config);
}

export async function translate(token: string, text: string) {
  return fetch("https://chat.planted-relay.com/translate", { method: "POST", headers: headers(token), body: text });
}

// The spread may give another method.
export async function forward(token: string, options: object) {
  const config = { method: "POST", ...options };
  return fetch(`https://chat.planted-relay.com/forward/${token}`, config);
}

function headers(token: string) {
  return new Map([["Authorization", token]]) as never;
}
