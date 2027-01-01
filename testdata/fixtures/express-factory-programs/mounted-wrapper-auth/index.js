const express=require('express');
const auth=(q,s,n)=>{ if(!q.headers.authorization) return s.status(401).send('no'); n(); };
function site(){ const app=express(); app.get('/open',(q,s)=>s.send('R1')); return app; }
const main=site(); main.use(auth); const sub=site(); sub.get('/late',(q,s)=>s.send('R2')); main.use('/sub',sub); main.get('/mine',(q,s)=>s.send('R3'));
main.listen(0);
