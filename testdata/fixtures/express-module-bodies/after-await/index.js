const express = require('express');
const m = require('./m');
const app = express();
if (m.r) app.use('/a', m.r);
app.listen(0);
