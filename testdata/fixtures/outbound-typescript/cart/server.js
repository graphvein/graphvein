const express = require('express');
const request = require('request');

const app = express();

// A host from the environment with a code default, bound once at module
// level (OB-A5 with an OB-E5 host): no Compose value sets it, so the
// default names service inventory (SI-3).
var inventoryHost = process.env.INVENTORY_HOST || 'inventory';

app.get('/cart/:sku', (req, res) => {
  // npm request with a callback (OB-TS6).
  request('http://' + inventoryHost + ':4000/stock', (err, r, body) => res.send(body));
});

// request.defaults with a baseUrl from the environment (join
// request.baseUrl): Compose sets USERS_URL for cart (SI-2).
const users = request.defaults({ baseUrl: process.env.USERS_URL });

app.get('/cart/owner', (req, res) => {
  users.get('/users/me', (err, r, body) => res.send(body));
});

// The options form with a literal Compose host and a method (SI-1).
app.post('/cart/reserve', (req, res) => {
  request({ uri: 'http://inventory:4000/stock', method: 'POST' }, () => res.send('ok'));
});

// A host binding written again: the authority is not read.
var otherHost = process.env.OTHER_HOST || 'users';
otherHost = 'elsewhere';

app.get('/cart/other', (req, res) => {
  request('http://' + otherHost + ':3000/users', () => res.end());
});

app.listen(8080);
