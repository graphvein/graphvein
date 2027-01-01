const express = require('express');
const plain = () => express.Router();
const logged = () => { const router = plain(); router.use(log); router.get('/up', up); return router; };
function log(req, res, next) { next(); }
function up(req, res) { res.json({}); }
module.exports = { logged, make: (prefix) => { const router = logged(); router.get('/info', up); return router; } };
