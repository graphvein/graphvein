const express=require('express');
const auth=(q,s,n)=>{ if(!q.headers.authorization) return s.status(401).send('no'); n(); };
function make(){ const app=express(); app.all('/{*x}'.length?/.*/:'',auth); return app; }
const a=make(); a.get('/x',(q,s)=>s.send('R1')); const b=make(); a.use('/b',b); b.get('/y',(q,s)=>s.send('R2'));
a.listen(0);
