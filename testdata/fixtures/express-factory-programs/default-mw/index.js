const express=require('express');
const auth=(q,s,n)=>{ if(!q.headers.authorization) return s.status(401).send('no'); n(); };
const noop=(q,s,n)=>n();
function make(mw=auth){ const r=express.Router(); r.use(mw); r.get('/b',(q,s)=>s.send('R1')); return r; }
const app=express(); const a=make(); a.get('/x',(q,s)=>s.send('R2')); const b=make(noop); b.get('/y',(q,s)=>s.send('R3')); app.use('/a',a); app.use('/b',b);
app.listen(0);
