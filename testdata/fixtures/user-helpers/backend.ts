import express from 'express';
const app = express();
function handle(req, res) { res.json({}); }
app.get('/t163/api/items', handle);
app.post('/t163/api/items', handle);
app.get('/t163/api/items/:id', handle);
app.put('/t163/api/items/:id', handle);
app.delete('/t163/api/items/:id', handle);
app.get('/t163/api/pages', handle);
app.post('/t163/api/settings/name', handle);
app.put('/t163/api/settings/open', handle);
app.get('/t163/open/status', handle);
app.listen(3000);
