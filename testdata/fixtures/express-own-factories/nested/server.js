const express = require('express');
const { logged, make } = require('./base');
const app = express();
const users = make('users');
users.get('/users', list);
const orders = make('orders');
orders.get('/orders', list);
const extra = logged();
extra.get('/extra', list);
app.use('/u', users);
app.use('/o', orders);
app.use('/x', extra);
app.listen(3000);
function list(req, res) { res.json([]); }
