const express=require('express');
const make=()=>{ const r=express.Router(); r.get('/body',(q,s)=>s.send('R1')); return r; };
const app=express();
const [a,b]=[1,2].map(()=>make());
a.get('/only-a',(q,s)=>s.send('R2')); app.use('/a',a); app.use('/b',b);
const c=make(); c.get('/only-c',(q,s)=>s.send('R3')); app.use('/c',c);
app.listen(0);
