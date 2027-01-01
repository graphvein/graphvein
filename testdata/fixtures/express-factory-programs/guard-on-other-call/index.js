const express=require('express');
const auth=(q,s,n)=>{ if(!q.headers.authorization) return s.status(401).send('no'); n(); };
const n=(q,s)=>s.send('no');
function mk(){ const r=express.Router(); return r; }
const a=mk(); a.use(auth); const b=mk();
function h(q,s){ s.send('R1'); }
a.get('/x',h); b.get('/y',h);
const app=express(); app.use('/a',a); app.use('/b',b); app.listen(0);
