const express=require('express');
function inner(){ const r=express.Router(); r.get('/i',(q,s)=>s.send('R1')); return r; }
function outer(){ const r=inner(); r.get('/o',(q,s)=>s.send('R2')); return r; }
const app=express();
const a=outer(); a.get('/a',(q,s)=>s.send('R3')); const b=outer(); b.get('/b',(q,s)=>s.send('R4')); const c=inner(); c.get('/c',(q,s)=>s.send('R5'));
app.use('/a',a); app.use('/b',b); app.use('/c',c);
app.listen(0);
