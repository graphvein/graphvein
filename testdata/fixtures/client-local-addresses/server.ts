import express from 'express';
const app = express();
app.get('/:name', (req, res) => res.json({}));
app.listen(3000);
