const express=require('express');
const make=(()=>{ const r=express.Router(); r.get('/s',(q,s)=>s.send('R1')); return ()=>r; })();
const app=express(); const a=make(); a.get('/a',(q,s)=>s.send('R2')); const b=make(); b.get('/b',(q,s)=>s.send('R3'));
app.use('/x',a); app.use('/y',b);
app.listen(0);
