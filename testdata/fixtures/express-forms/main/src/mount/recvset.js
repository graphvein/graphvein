const express = require('express');
const app = express();
async function setup(a) { a.set('x', 1); a.locals.k = 1; a.disable('etag'); }
setup(app);
app.get('/c/recvset', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
