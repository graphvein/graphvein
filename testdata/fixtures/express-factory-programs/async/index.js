const express=require('express');
async function mk(){ const a=express(); a.get('/b',(q,s)=>s.send('R1')); return a; }
(async()=>{ const a=await mk(); a.get('/x',(q,s)=>s.send('R2')); const b=await mk(); b.get('/y',(q,s)=>s.send('R3')); a.use('/sub',b); a.listen(0); })();
mk().then(c=>{ c.get('/z',(q,s)=>s.send('R4')); c.listen(0); });
