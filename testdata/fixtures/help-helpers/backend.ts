import express from 'express';
const app = express();
function handle(req, res) { res.json({}); }
app.get('/api/v1/users', handle);
app.get('/api/v1/users/:id', handle);
app.get('/api/v1/reports', handle);
app.post('/api/v1/settings/name', handle);
app.listen(3000);
