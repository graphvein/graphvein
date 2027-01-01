import express from 'express';
const app = express();
function handler() {}
app.get('/t212/articles', handler);
app.get('/t212/articles/:slug', handler);
app.listen(8080);
