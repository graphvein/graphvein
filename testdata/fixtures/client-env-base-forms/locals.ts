// Row EB-4: function-local consts; module consts read through the existing rule.
const MODULE_BASE = (process.env.EB_A ?? process.env.EB_B ?? "").replace(/\/$/, "");
export function m1() { return fetch(`${MODULE_BASE}/api/eb`); }
export const iife = (async () => {
  const base = (process.env.EB_A ?? process.env.EB_B ?? "").replace(/\/$/, "");
  await fetch(`${base}/api/eb/jobs`, { method: "POST" });
  return fetch(`${base}/api/eb?job=1`);
})();
export function l1() {
  const base = process.env.EB_A || process.env.EB_B || "http://127.0.0.1:7860";
  return fetch(`${base}/api/eb`);
}
export function l2() {
  const base = (process.env.EB_A ?? "").replace(/\/+$/, "");
  const poll = () => fetch(`${base}/api/eb`);
  return poll();
}
// Refused: let, a use before the declaration, a shadowing parameter.
export function r1() {
  let base = (process.env.EB_A ?? process.env.EB_B ?? "").replace(/\/$/, "");
  return fetch(`${base}/api/eb`);
}
export function r2() {
  const send = (base: string) => fetch(`${base}/api/eb`);
  const base = (process.env.EB_A ?? process.env.EB_B ?? "").replace(/\/$/, "");
  return send(base);
}
export function r3() {
  const base = (process.env.EB_A ?? process.env.EB_B ?? "/base").replace(/\/$/, "");
  return fetch(`${base}/api/eb`);
}
export function r4() {
  const sent = fetch(`${base}/api/eb`);
  const base = (process.env.EB_A ?? process.env.EB_B ?? "").replace(/\/$/, "");
  return sent;
}
