import express from 'express';
const app = express();
const api = express.Router();
export function handler() {}
api.get('/t034-genres/movie', handler);
api.get('/t034-genres/tv', handler);
api.get('/t034-items/featured', handler);
api.get('/t034-items/:id', handler);
api.delete('/t034-items/:id', handler);
api.get('/t034-members/:id/t034-edit', handler);
api.post('/t034-teams/:id/t034-edit', handler);
app.use('/t034-api', api);
