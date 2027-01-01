import express from 'express';
const app = express();
function handler() {}
app.get('/t212e/:name', handler);
app.listen(3000);
