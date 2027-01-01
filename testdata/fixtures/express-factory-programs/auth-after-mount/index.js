const express=require('express');
const auth=(q,s,n)=>{ if(!q.headers.authorization) return s.status(401).send('no'); n(); };
function make(){ const r=express.Router(); r.get('/pub',(q,s)=>s.send('R1')); r.use('/priv',auth); return r; }
const app=express();
const a=make(); a.get('/priv/x',(q,s)=>s.send('R2')); a.get('/free',(q,s)=>s.send('R3'));
const b=make(); b.get('/priv/y',(q,s)=>s.send('R4')); 
app.use('/a',a); app.use('/b',b);
app.listen(0);
