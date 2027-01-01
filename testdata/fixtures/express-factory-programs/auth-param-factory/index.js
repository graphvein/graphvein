const express=require('express');
const auth=(q,s,n)=>{ if(!q.headers.authorization) return s.status(401).send('no'); n(); };
function make(opts){ const r=express.Router(); if(opts.auth) r.use(auth); r.get('/b',(q,s)=>s.send('R1')); return r; }
const app=express(); const a=make({auth:true}); a.get('/x',(q,s)=>s.send('R2')); const b=make({}); b.get('/y',(q,s)=>s.send('R3')); app.use('/a',a); app.use('/b',b);
app.listen(0);
