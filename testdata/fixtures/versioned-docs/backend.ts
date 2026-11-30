import express from 'express';
const app = express();
function handle(req, res) { res.json({}); }
app.get('/t096-vd/items', handle);
app.post('/t096-vd/items', handle);
app.listen(3000);
