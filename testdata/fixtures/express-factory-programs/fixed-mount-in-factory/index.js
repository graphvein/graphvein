const express=require('express');
const app=express();
function make(){ const r=express.Router(); app.use('/fixed',r); r.get('/b',(q,s)=>s.send('R1')); return r; }
const a=make(); a.get('/x',(q,s)=>s.send('R2')); const b=make(); b.get('/y',(q,s)=>s.send('R3')); app.use('/more',b);
app.listen(0);
