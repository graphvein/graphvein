const express = require('express');
const { deny, denies, ends, passes, wrap, createHandlers, mark, check, page, ping, save } = require('@forms/kit');
const { tail } = require('@forms/kit/extra');
const { gate } = require('express-unlisted');

const app = express();
app.use(express.json());
const handlers = createHandlers({ keys: [] });
const { list } = createHandlers({ keys: [1] });
const own = (req, res) => { res.json({ own: 1 }); };

app.get('/b/ping', ping);
app.get('/b/member', handlers.list);
app.post('/b/add', handlers.add);
app.post('/b/save', save);
app.get('/b/echo', handlers.echo);
app.get('/b/destructured', list);
app.get('/b/mark', mark, own);
app.get('/b/check', check({ no: 'no' }), own);
app.get('/b/checked', check({ no: 'no' }), handlers.list);
app.get('/b/outside', gate({}), handlers.list);
app.get('/b/page', page(1));
app.get('/b/tail', tail);
app.get('/b/both', check({ no: 'no' }), tail);
app.get('/b/own', own);
// What the package's middleware does to a status written here.
const made = (req, res) => { res.status(201).json({ made: 1 }); };
app.get('/b/deny', deny, made);
app.get('/b/denies', denies({}), made);
app.get('/b/ends', ends, made);
app.get('/b/passes', passes, made);
app.get('/b/passesown', passes, own);
app.get('/b/wrapped', wrap(made));
app.get('/b/wrappedlist', wrap(handlers.list));
module.exports = app;
