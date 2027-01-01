const express=require('express');
function mk(){ const a=express(); a.use((q,s)=>s.status(404).send('nf')); return a; }
const a=mk(); a.get('/x',(q,s)=>s.send('R1')); a.listen(0); const b=mk(); b.get('/y',(q,s)=>s.send('R2')); b.listen(0);
