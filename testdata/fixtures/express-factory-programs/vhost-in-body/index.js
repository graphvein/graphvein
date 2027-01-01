const express=require('express');
const root=express(); const wrap=(m,a)=>a;
function sub(){ const a=express(); root.use('/api',wrap('m',a)); return a; }
const a=sub(); a.get('/x',(q,s)=>s.send('R1')); const b=sub(); b.get('/y',(q,s)=>s.send('R2')); root.listen(0);
