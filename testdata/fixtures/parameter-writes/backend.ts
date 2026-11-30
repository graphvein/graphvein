import express from 'express';
const app = express();
function handle(req, res) { res.json({}); }
app.get('/t082-writes/item', handle);
app.post('/t082-writes/item', handle);
app.listen(3000);
