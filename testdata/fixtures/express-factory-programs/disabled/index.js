const express=require('express');
function mk(){ const r=express.Router(); r.get('/b',(q,s)=>s.send('R1')); return r; }
const app=express(); const a=mk(); if(process.env.NOPE){ a.get('/x',(q,s)=>s.send('R2')); app.use('/c',mk()); } app.use('/a',a); app.listen(0);
