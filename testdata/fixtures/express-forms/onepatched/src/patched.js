// The response of this app is patched, for the router and the app mounted
// on it too.
const express = require('express');
const app = express();
const below = express();
const router = express.Router();
const json = express.response.json;
app.response.json = function (body) { return json.call(this, { wrapped: body }); };
app.get('/a/own', (req, res) => { res.json({ a: 1 }); });
router.get('/routed', (req, res) => { res.json({ a: 1 }); });
below.get('/sub', (req, res) => { res.json({ a: 1 }); });
app.use('/a', router);
app.use('/b', below);
module.exports = app;
