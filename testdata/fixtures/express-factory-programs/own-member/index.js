const express=require('express');
function make(){ const r=express.Router(); r.title='notes'; r.prefix='/v1'; return r; }
const app=express();
const a=make(); a.get('/x',(q,s)=>s.send('R1')); app.use('/a',a);
const b=make(); b.get('/y',(q,s)=>s.send('R2')); app.use('/b',b);
app.listen(0);
