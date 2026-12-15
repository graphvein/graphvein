import express from 'express';
import ky from 'ky';

const app = express();
app.get('/legacy', (req, res) => res.send('ok'));

// ky 1 reads prefixUrl, ky 2 throws on it: the base options of a ky whose
// major version is not 2 are not read (base_not_read).
export function legacyUsers() {
  return ky.get('users', { prefixUrl: process.env.USERS_URL });
}
