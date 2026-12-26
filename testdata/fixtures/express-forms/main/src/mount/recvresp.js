const express = require('express');
const app = express();
async function setup(a) { a.response.json = function () { return this.send('changed'); }; }
setup(app);
app.get('/c/recvresp', (req, res) => { res.json({ h: 1 }); });
module.exports = app;
