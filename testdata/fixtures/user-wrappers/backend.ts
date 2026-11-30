import express from 'express';
const app = express();
function handle(req, res) { res.json({}); }
app.get('/t088-ud/items', handle);
app.post('/t088-ud/items', handle);
app.put('/t088-ud/items', handle);
app.delete('/t088-ud/items/:id', handle);
app.post('/t088-ud/upload', handle);
app.get('/t088-ud/events', handle);
app.listen(3000);
