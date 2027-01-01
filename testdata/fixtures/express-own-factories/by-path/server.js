const express = require('express');
const make = () => { const router = express.Router(); router.get('/items', list); return router; };
const app = express();
app.use('/closed', requireLogin, make());
app.use('/open', make());
const late = make();
// Added after the routes of the function: it does not run before them.
late.use(requireLogin);
late.get('/more', list);
app.use('/late', late);
app.listen(3000);
function requireLogin(req, res, next) { if (!req.headers.authorization) return res.status(401).end(); next(); }
function list(req, res) { res.json([]); }
