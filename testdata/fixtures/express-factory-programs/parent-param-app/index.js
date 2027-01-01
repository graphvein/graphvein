const express=require('express');
function sub(parent){ const a=express(); parent.use('/api',a); return a; }
const root=express(); const a=sub(root); a.get('/x',(q,s)=>s.send('R1')); const b=sub(root); b.get('/y',(q,s)=>s.send('R2')); root.listen(0);
