const express=require('express');
function make(){ const r=express.Router(); r.get('/body',(q,s)=>s.send('R1')); return r; }
const app=express();
const id=x=>x;
const a=id(make()); a.get('/a1',(q,s)=>s.send('R2'));
const b=make(); b.get('/b1',(q,s)=>s.send('R3'));
app.use('/a',a); app.use('/b',b);
app.listen(0);
