const express = require('express');
const app = express();
app.use('/a', require('./m').r);
app.listen(0);
