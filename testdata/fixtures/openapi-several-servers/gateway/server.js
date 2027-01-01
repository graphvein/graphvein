const express = require('express');
const app = express();
function forward() {}
app.get('/t212s/users', forward);
app.get('/t212s/invoices', forward);
app.listen(8079);
