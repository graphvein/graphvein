const express = require('express');
const m = require('./m');
const app = express();
app.use('/a', m.r);
app.use('/b', m.other);
app.listen(0);
