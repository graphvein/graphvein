const express=require('express');
function mk(){ const r=express.Router(); r.param('id',(q,s,n,id)=>{ if(!q.headers.authorization) return s.status(401).end(); n(); }); return r; }
const a=mk(); a.get('/u/:id',(q,s)=>s.send('R1')); const b=mk(); b.get('/w',(q,s)=>s.send('R2'));
const app=express(); app.use('/a',a); app.use('/b',b); app.listen(0);
