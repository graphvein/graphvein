const express=require('express');
function sub(parent){ const a=express(); parent.use('/api',a); return a; }
const root=express(); const a=sub(root); a.get('/x',(q,s)=>s.send('R1')); root.listen(0);
