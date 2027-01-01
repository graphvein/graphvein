const express=require('express');
function make(){ const r=express.Router(); r.get('/body',(q,s)=>s.send('R1')); return r; }
const app=express();
let r=make(); r.get('/one',(q,s)=>s.send('R2')); app.use('/a',r);
r=make(); r.get('/two',(q,s)=>s.send('R3')); app.use('/b',r);
app.listen(0);
