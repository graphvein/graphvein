// Rows EB-2 and EB-3: environment chains and trailing-slash removal at the request site.
export function c1() { return fetch(`${process.env.EB_A ?? process.env.EB_B ?? ""}/api/eb`); }
export function c2() { return fetch(`${process.env.EB_A || process.env.EB_B || "http://localhost:8080"}/api/eb`); }
export function c3() { return fetch(`${process.env.EB_A ?? (process.env.EB_B ?? "")}/api/eb`); }
export function c4() { return fetch(`${(process.env.EB_A ?? process.env.EB_B ?? "").replace(/\/$/, "")}/api/eb`); }
export function c5() { return fetch(`${(process.env.EB_A ?? "").replace(/\/+$/g, "")}/api/eb`); }
export function c6() { return fetch(`${import.meta.env.EB_A ?? process.env.EB_B ?? "https://[::1]:3000"}/api/eb`); }
export function c7() { return fetch((process.env.EB_A || process.env.EB_B || "").replace(/\/$/, "") + "/api/eb"); }
// Refused (row EB-D): the rules before T086 apply.
export function d1() { return fetch(`${process.env.EB_A ?? process.env.EB_B ?? "https://api.github.com"}/api/eb`); }
export function d2() { return fetch(`${process.env.EB_A ?? process.env.EB_B ?? "/base"}/api/eb`); }
export function d3() { return fetch(`${(process.env.EB_A ?? process.env.EB_B) || ""}/api/eb`); }
export function d4(other: string) { return fetch(`${process.env.EB_A ?? other ?? ""}/api/eb`); }
export function d5() { return fetch(`${process.env.EB_A ?? process.env.EB_B}/api/eb`); }
export function d6() { return fetch(`${(process.env.EB_A ?? "").replace("/", "")}/api/eb`); }
export function d7() { return fetch(`${(process.env.EB_A ?? "").replace(/\//g, "")}/api/eb`); }
export function d8() { return fetch(`${(process.env.EB_A ?? "").trim()}/api/eb`); }
export function d9() { return fetch(`${(process.env.EB_A ?? "").replace(/\/$/m, "")}/api/eb`); }
export function d10() { return fetch(`${(process.env.EB_A ?? "").replace(/\/$/, "/")}/api/eb`); }
export function d11() { return fetch(`${(process.env.EB_A ?? "").replaceAll("/", "")}/api/eb`); }
export function d12() { return fetch(`${process.env.EB_A ?? process.env.EB_B ?? "http://localhost:8080/"}/api/eb`); }
export function d13() { return fetch(`${process.env.EB_A || "/base"}/api/eb`); }
export function d14() { return fetch(`${process.env.EB_A ?? process.env.EB_B ?? "api"}/api/eb`); }
export function d15() { return fetch(`${process.env.EB_A.replace(/\/$/, "")}/api/eb`); }
export function d16() { return fetch(`${process.env.EB_A?.replace(/\/$/, "")}/api/eb`); }
