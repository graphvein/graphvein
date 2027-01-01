const express=require('express');
const root=express();
function inner(){ const a=express(); root.use('/api',a); return a; }
function outer(){ const a=inner(); a.get('/both',(q,s)=>s.send('R1')); return a; }
const a=outer(); a.get('/x',(q,s)=>s.send('R2'));
const b=outer(); b.get('/y',(q,s)=>s.send('R3'));
root.listen(0);
