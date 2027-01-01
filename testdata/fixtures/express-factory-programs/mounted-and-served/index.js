const express=require('express');
const root=express();
function sub(){ const a=express(); root.use('/api',a); return a; }
const a=sub(); a.get('/x',(q,s)=>s.send('R1'));
const b=sub(); b.get('/y',(q,s)=>s.send('R2'));
root.listen(0); b.listen(0);
