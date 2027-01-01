const express=require('express');
function mk(){ const a=express.Router(); a.get('/p',(q,s)=>s.send('R1')); return a; }
const a=mk(), b=mk(); a.use('/b',b); b.get('/q',(q,s)=>s.send('R2')); const root=express(); root.use('/r',a); root.use('/s',b); root.listen(0);
