const express=require('express');
const root=express();
function sub(){ const a=express(); root.use('/api',a); return a; }
const a=sub(); a.get('/x',(q,s)=>s.send('R1')); root.listen(0);
