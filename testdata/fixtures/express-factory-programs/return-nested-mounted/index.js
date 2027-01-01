const express=require('express');
function api(){ const a=express(); a.get('/p',(q,s)=>s.send('R1')); return a; }
function site(){ const s=express(); s.use('/api',api()); s.get('/h',(q,s)=>s.send('R2')); return s; }
const a=site(), b=site(); const root=express(); root.use('/one',a); root.use('/two',b); a.get('/z',(q,s)=>s.send('R3')); root.listen(0);
