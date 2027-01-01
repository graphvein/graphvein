const express = require('express');
const make = require('./make');
const app = express();
app.use('/made', make());
app.listen(3000);
