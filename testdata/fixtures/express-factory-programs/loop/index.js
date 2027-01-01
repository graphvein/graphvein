const express=require('express');
function make(){ const r=express.Router(); r.get('/body',(q,s)=>s.send('R1')); return r; }
const app=express();
for(const p of ['/a','/b']){ const r=make(); if(p==='/a') r.get('/x',(q,s)=>s.send('R2')); app.use(p,r); }
app.listen(0);
