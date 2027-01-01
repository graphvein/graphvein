const express=require('express');
function a(){ const r=express.Router(); r.get('/a',(q,s)=>s.send('R1')); return r; }
function b(){ const r=express.Router(); r.get('/b',(q,s)=>s.send('R2')); return r; }
const app=express();
const r=process.env.K?a():b(); r.get('/z',(q,s)=>s.send('R3'));
app.use('/m',r);
app.listen(0);
