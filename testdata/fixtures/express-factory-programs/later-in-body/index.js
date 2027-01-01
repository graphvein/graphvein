const express=require('express');
const auth=(q,s,n)=>{ if(!q.headers.authorization) return s.status(401).send('no'); n(); };
function make(){ const r=express.Router(); process.nextTick(()=>r.use(auth)); return r; }
const app=express(); const a=make(); a.get('/x',(q,s)=>s.send('R2')); const b=make(); app.use('/a',a); app.use('/b',b);
app.listen(0);
