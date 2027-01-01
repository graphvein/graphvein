const express=require('express');
function mk(){ const a=express(); a.get('/p',(q,s)=>s.send('R1')); return a; }
const a=mk(); const root=express(); const mountAll=(r)=>{ r.use('/deep',a); }; mountAll(root); root.listen(0); const c=mk(); c.get('/c',(q,s)=>s.send('R2')); c.listen(0);
