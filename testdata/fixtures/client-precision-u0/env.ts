// Row CP-5: environment bases with a literal fallback.
const LOCAL = process.env.API_URL ?? 'http://localhost:8080';
const GITHUB = process.env.API_URL ?? 'https://api.github.com';
export function e1() { return fetch(`${process.env.API_URL ?? ''}/t081-env`); }
export function e2() { return fetch(`${process.env.API_URL || '/base'}/t081-env`); }
export function e3() { return fetch(`${import.meta.env.VITE_API ?? 'http://localhost:8080'}/t081-env`); }
export function e4() { return fetch(`${process.env.API_URL ?? 'http://127.0.0.1'}/t081-env`); }
export function e5() { return fetch(`${process.env.API_URL ?? 'https://[::1]:3000'}/t081-env`); }
export function e6() { return fetch(`${LOCAL}/t081-env`); }
export function e7() { return fetch(`${process.env.API_URL ?? 'https://api.github.com'}/t081-env`); }
export function e8() { return fetch(`${process.env.API_URL ?? 'http://localhost:8080/'}/t081-env`); }
export function e9() { return fetch(`${process.env.API_URL ?? 'api'}/t081-env`); }
export function e10() { return fetch(`${process.env.API_URL ?? '//cdn.example.com'}/t081-env`); }
export function e11() { return fetch(`${GITHUB}/t081-env`); }
