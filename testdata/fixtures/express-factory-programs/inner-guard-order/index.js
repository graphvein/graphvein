const express=require('express');
const auth=(q,s,n)=>{ if(!q.headers.authorization) return s.status(401).send('no'); n(); };
function base(){ const a=express(); a.use('/adm',auth); return a; }
function full(){ const a=base(); a.get('/adm/x',(q,s)=>s.send('R1')); a.get('/o',(q,s)=>s.send('R2')); return a; }
const m=express(); m.use('/1',full()); m.use('/2',full()); m.listen(0);
