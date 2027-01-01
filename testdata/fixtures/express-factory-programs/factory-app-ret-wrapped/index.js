const express=require('express');
function api(){ const a=express(); a.get('/p',(q,s)=>s.send('R1')); const o=express(); o.use('/v1',a); return o; }
const x=api(); x.get('/q',(q,s)=>s.send('R2')); const y=api(); y.get('/r',(q,s)=>s.send('R3')); x.use('/y',y); x.listen(0);
