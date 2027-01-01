const express=require('express');
function make(parent,at){ const r=express.Router(); parent.use(at,r); r.get('/b',(q,s)=>s.send('R1')); return r; }
const app=express(); const a=make(app,'/a'); a.get('/x',(q,s)=>s.send('R2')); const b=make(app,'/b'); b.get('/y',(q,s)=>s.send('R3'));
app.listen(0);
