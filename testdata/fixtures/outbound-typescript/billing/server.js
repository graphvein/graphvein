// Not a Compose service: its route is only a suggested target.
const express = require('express');

const app = express();
app.post('/invoices', (req, res) => res.json({}));
app.listen(5000);
