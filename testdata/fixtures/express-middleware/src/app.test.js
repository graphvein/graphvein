const express = require('express');
const { requireToken } = require('./auth');
const { mounted } = require('./mounted');

// A test mounts a served router behind a middleware of its own: the route
// takes nothing from it (SH-E42).
const app = express();
app.use(requireToken);
app.use('/mounted', mounted);
