import axios from 'axios';
import express from 'express';
import got from 'got';
import ky from 'ky';
import { request } from 'undici';
import fetch from 'node-fetch';
import { config } from './config';
import { report } from './lib/reports';

export { report };

// This file registers server routes: its calls run in Node.js (side
// route_file).
const app = express();
app.get('/orders/summary', (_req, res) => res.json({}));

// OB-E5 through an axios instance: Compose sets USERS_URL for orders (SI-2).
const users = axios.create({ baseURL: process.env.USERS_URL });

export async function me() {
  return users.get('/users/me');
}

// A fetch template on an environment base (OB-A4, SI-2).
export async function allUsers() {
  return globalThis.fetch(`${process.env.USERS_URL}/users`);
}

// got prefixUrl from the environment (OB-TS1, join got.prefixUrl); the
// base carries a path (/api) that the join keeps.
export async function profile() {
  return got.get('profile', { prefixUrl: process.env.USERS_API });
}

// got refuses a leading slash with prefixUrl (TG-03): no request.
export async function refused() {
  return got('/users', { prefixUrl: process.env.USERS_URL });
}

// ky baseUrl with a rooted input (OB-TS2, ky 2): the base's path is
// replaced (TK-02).
export async function kyUsers() {
  return ky.get('/users', { baseUrl: process.env.USERS_API });
}

// ky prefix with a literal origin naming the Compose service (SI-1).
export async function kyProfile() {
  return ky('profile', { prefix: 'http://users:3000/api' });
}

// undici request to a literal Compose host: only users' /health is a
// candidate, although orders serves /health too (SI-1, PL-L8).
export async function usersHealth() {
  return request('http://users:3000/health');
}

// node-fetch to a literal public host: an external system (SI-E1).
export async function charge() {
  return fetch('https://api.stripe.com/v1/charges', { method: 'POST' });
}

// An environment value naming a public host (SI-E2).
export async function refund() {
  return fetch(`${process.env.STRIPE_URL}/refunds`, { method: 'POST' });
}

// The env_file value names inventory (SI-9).
export async function search() {
  return fetch(`${process.env.SEARCH_URL}/stock`);
}

// A code default naming a service no deployment value overrides (SI-3).
export async function reserve() {
  return fetch(`${process.env.INVENTORY_URL || 'http://inventory:4000'}/stock`, { method: 'POST' });
}

// No value anywhere: unplaced; the path matches one route (a suggested
// target, never a link).
export async function invoice() {
  return fetch(`${process.env.BILLING_URL}/invoices`, { method: 'POST' });
}

// A placeholder host outside documentation (SI-6 placeholder_host).
export async function example() {
  return fetch('http://example.com/users');
}

// A relative URL: Node.js clients refuse it (relative_url_without_base).
export async function relative() {
  return axios.get('/orders');
}

// A configuration object base (OB-A7, base_not_read).
const api = axios.create({ baseURL: config.apiUrl });

export async function configured() {
  return api.get('/users');
}

// One of two: an if over a flag picks a service or a public host.
export async function either(flag: boolean) {
  return globalThis.fetch(flag ? 'http://users:3000/users' : 'https://api.github.com/orgs');
}

// A planted credential default: withheld, never stored.
export async function credentialed() {
  return globalThis.fetch(`${process.env.PARTNER_URL || 'https://partner:planted-pass-9921@partner.example.org'}/feed`);
}

// Row OB-A10: fetch keeps `//` as written (TF-04): unplaced,
// path_double_slash, never matched.
export async function doubled() {
  return globalThis.fetch(process.env.USERS_URL + '//users');
}

// fetch removes dot segments before sending (TF-05): linked as /users.
export async function dotted() {
  return globalThis.fetch(`${process.env.USERS_URL}/api/../users`);
}

// Two origins with the same path stay two alternatives: users serves
// /users, inventory does not.
export async function twoHosts(flag: boolean) {
  return globalThis.fetch(flag ? 'http://users:3000/users' : 'http://inventory:4000/users');
}
