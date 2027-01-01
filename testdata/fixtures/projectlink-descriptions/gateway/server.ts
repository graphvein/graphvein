import express from 'express';
const app = express();
function forward() {}
app.get('/t212/login', forward);
app.get('/t212/cards', forward);
app.delete('/t212/cards/:id', forward);
app.listen(8079);
