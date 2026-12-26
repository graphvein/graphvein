// Row SH-E39: TypeScript's `this` parameter is none at run time.
const express = require('express');
const app = express();
function mark(this: any, req: any, res: any, next: any) { res.status(202); next(); }
function own(this: any, req: any, res: any) { const s = req.query.s; res.status(201).json({ a: s }); }
app.get('/i/mark', mark, (req: any, res: any) => { res.json({ a: 1 }); });
app.get('/i/inline', function (this: any, req: any, res: any, next: any) { res.status(202); next(); }, (req: any, res: any) => { res.json({ a: 1 }); });
app.get('/i/own', own);
module.exports = app;
