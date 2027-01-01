const express = require('express');
const { r, two } = require('./m');
const app = express();
app.use('/a', r);
app.use('/b', two);
app.listen(0);
